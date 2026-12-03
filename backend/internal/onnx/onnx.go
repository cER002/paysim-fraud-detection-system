// Package onnx loads and runs the PaySim fraud detection models
package onnx

import (
	"errors"
	"fmt"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

// FraudModel holds a loaded ONNX session
type FraudModel struct {
	mu      sync.Mutex
	closed  bool
	session *ort.DynamicAdvancedSession
}

// NewFraudModel creates a FraudModel with a dynamic ONNX session
func NewFraudModel(modelPath string) (model *FraudModel, err error) {
	model = &FraudModel{}

	defer func() {
		if err != nil {
			err = errors.Join(err, model.Close())
			model = nil
		}
	}()

	model.session, err = ort.NewDynamicAdvancedSession(
		modelPath,
		[]string{
			"type_name",
			"amount",
			"origin_balance_old",
			"destination_balance_old",
		},
		[]string{"label", "probabilities"},
		nil,
	)
	if err != nil {
		return model, fmt.Errorf("create ONNX session: %w", err)
	}

	return model, nil
}

// Close destroys the FraudModel's session
func (m *FraudModel) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return nil
	}
	m.closed = true

	var err error

	if m.session != nil {
		err = errors.Join(err, m.session.Destroy())
	}

	return err
}

// Predict does a single prediction by calling BatchPredict with one row
func (m *FraudModel) Predict(
	typeName string,
	amount, originBalanceOld, destinationBalanceOld float32,
) (label int64, class1Probability float32, err error) {
	predictions, err := m.BatchPredict([]TransactionFeatures{{
		TypeName:              typeName,
		Amount:                amount,
		OriginBalanceOld:      originBalanceOld,
		DestinationBalanceOld: destinationBalanceOld,
	}})
	if err != nil {
		return 0, 0, err
	}

	return predictions[0].Label, predictions[0].Class1Probability, nil
}

// TransactionFeatures contains the model inputs for one transaction
type TransactionFeatures struct {
	TypeName              string
	Amount                float32
	OriginBalanceOld      float32
	DestinationBalanceOld float32
}

// Prediction contains the model's label and class-1 probability
type Prediction struct {
	Label             int64
	Class1Probability float32
}

// BatchPredict runs ONNX once for all rows and returns results in the same order
func (m *FraudModel) BatchPredict(rows []TransactionFeatures) (predictions []Prediction, err error) {
	if len(rows) == 0 {
		return []Prediction{}, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return nil, fmt.Errorf("fraud model is closed")
	}

	shape := ort.NewShape(int64(len(rows)), 1)
	typeNames := make([]string, len(rows))
	amounts := make([]float32, len(rows))
	originBalances := make([]float32, len(rows))
	destinationBalances := make([]float32, len(rows))

	for i, row := range rows {
		typeNames[i] = row.TypeName
		amounts[i] = row.Amount
		originBalances[i] = row.OriginBalanceOld
		destinationBalances[i] = row.DestinationBalanceOld
	}

	typeTensor, err := ort.NewStringTensor(shape)
	if err != nil {
		return nil, fmt.Errorf("create type_name batch tensor: %w", err)
	}
	defer func() {
		err = errors.Join(err, typeTensor.Destroy())
	}()

	if err := typeTensor.SetContents(typeNames); err != nil {
		return nil, fmt.Errorf("set type_name batch tensor: %w", err)
	}

	amountTensor, err := ort.NewTensor(shape, amounts)
	if err != nil {
		return nil, fmt.Errorf("create amount batch tensor: %w", err)
	}
	defer func() {
		err = errors.Join(err, amountTensor.Destroy())
	}()

	originTensor, err := ort.NewTensor(shape, originBalances)
	if err != nil {
		return nil, fmt.Errorf("create origin_balance_old batch tensor: %w", err)
	}
	defer func() {
		err = errors.Join(err, originTensor.Destroy())
	}()

	destinationTensor, err := ort.NewTensor(shape, destinationBalances)
	if err != nil {
		return nil, fmt.Errorf("create destination_balance_old batch tensor: %w", err)
	}
	defer func() {
		err = errors.Join(err, destinationTensor.Destroy())
	}()

	inputs := []ort.Value{
		typeTensor,
		amountTensor,
		originTensor,
		destinationTensor,
	}
	outputs := []ort.Value{nil, nil}

	// The dynamic session creates these output tensors during Run
	defer func() {
		for _, output := range outputs {
			if output != nil {
				err = errors.Join(err, output.Destroy())
			}
		}
	}()

	if err := m.session.Run(inputs, outputs); err != nil {
		return nil, fmt.Errorf("run ONNX batch: %w", err)
	}

	labelsTensor, ok := outputs[0].(*ort.Tensor[int64])
	if !ok {
		return nil, fmt.Errorf("unexpected label output type %T", outputs[0])
	}

	probabilitiesTensor, ok := outputs[1].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("unexpected probabilities output type %T", outputs[1])
	}

	labels := labelsTensor.GetData()
	probabilities := probabilitiesTensor.GetData()
	if len(labels) != len(rows) || len(probabilities) != len(rows)*2 {
		return nil, fmt.Errorf(
			"unexpected output sizes: labels=%d probabilities=%d rows=%d",
			len(labels),
			len(probabilities),
			len(rows),
		)
	}

	predictions = make([]Prediction, len(rows))
	for i, label := range labels {
		predictions[i] = Prediction{
			Label:             label,
			Class1Probability: probabilities[2*i+1],
		}
	}

	return predictions, nil
}

// InitializeRuntime takes in the libonnxruntime.so path and initializes the environment
// it should be called before any model or prediction
func InitializeRuntime(sharedLibraryPath string) error {
	if sharedLibraryPath == "" {
		return fmt.Errorf("ONNXRUNTIME_LIB is not set")
	}

	ort.SetSharedLibraryPath(sharedLibraryPath)

	if err := ort.InitializeEnvironment(); err != nil {
		return fmt.Errorf("An error has occurred while initializing the ONNX env: %w", err)
	}

	return nil
}

// ShutdownRuntime destroys the current global environment
// it should be called after every model and on going prediction is cleaned up
func ShutdownRuntime() error {
	if err := ort.DestroyEnvironment(); err != nil {
		return fmt.Errorf("An error has occurred while shutting down the ONNX env: %w", err)
	}

	return nil
}
