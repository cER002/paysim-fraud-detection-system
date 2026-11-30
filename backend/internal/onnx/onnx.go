// Package onnx loads and runs the PaySim fraud detection models
package onnx

import (
	"errors"
	"fmt"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

// FraudModel holds a loaded ONNX session with its tensors
type FraudModel struct {
	mu                    sync.Mutex
	closed                bool
	session               *ort.AdvancedSession
	typeName              *ort.StringTensor
	amount                *ort.Tensor[float32]
	originBalanceOld      *ort.Tensor[float32]
	destinationBalanceOld *ort.Tensor[float32]
	label                 *ort.Tensor[int64]
	probabilities         *ort.Tensor[float32]
}

// NewFraudModel creates a FraudModel with its input and output tensors
func NewFraudModel(modelPath string) (model *FraudModel, err error) {
	model = &FraudModel{}

	defer func() {
		if err != nil {
			err = errors.Join(err, model.Close())
			model = nil
		}
	}()

	model.typeName, err = ort.NewStringTensor(ort.NewShape(1, 1))
	if err != nil {
		return model, fmt.Errorf("create type_name tensor: %w", err)
	}

	model.amount, err = ort.NewTensor(ort.NewShape(1, 1), []float32{0})
	if err != nil {
		return model, fmt.Errorf("create amount tensor: %w", err)
	}

	model.originBalanceOld, err = ort.NewTensor(ort.NewShape(1, 1), []float32{0})
	if err != nil {
		return model, fmt.Errorf("create origin_balance_old tensor: %w", err)
	}

	model.destinationBalanceOld, err = ort.NewTensor(ort.NewShape(1, 1), []float32{0})
	if err != nil {
		return model, fmt.Errorf("create destination_balance_old tensor: %w", err)
	}

	model.label, err = ort.NewEmptyTensor[int64](ort.NewShape(1))
	if err != nil {
		return model, fmt.Errorf("create label tensor: %w", err)
	}

	model.probabilities, err = ort.NewEmptyTensor[float32](ort.NewShape(1, 2))
	if err != nil {
		return model, fmt.Errorf("create probabilities tensor: %w", err)
	}

	model.session, err = ort.NewAdvancedSession(
		modelPath,
		[]string{
			"type_name",
			"amount",
			"origin_balance_old",
			"destination_balance_old",
		},
		[]string{"label", "probabilities"},
		[]ort.Value{
			model.typeName,
			model.amount,
			model.originBalanceOld,
			model.destinationBalanceOld,
		},
		[]ort.Value{model.label, model.probabilities},
		nil,
	)
	if err != nil {
		return model, fmt.Errorf("create ONNX session: %w", err)
	}

	return model, nil
}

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

	if m.label != nil {
		err = errors.Join(err, m.label.Destroy())
	}

	if m.probabilities != nil {
		err = errors.Join(err, m.probabilities.Destroy())
	}

	if m.destinationBalanceOld != nil {
		err = errors.Join(err, m.destinationBalanceOld.Destroy())
	}

	if m.originBalanceOld != nil {
		err = errors.Join(err, m.originBalanceOld.Destroy())
	}

	if m.amount != nil {
		err = errors.Join(err, m.amount.Destroy())
	}

	if m.typeName != nil {
		err = errors.Join(err, m.typeName.Destroy())
	}

	return err
}

func (m *FraudModel) Predict(typeName string,
	amount, originBalanceOld, destinationBalanceOld float32,
) (label int64, fraudProbability float32, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return 0, 0, fmt.Errorf("Fraud model is closed")
	}

	if err := m.typeName.SetContents([]string{typeName}); err != nil {
		return 0, 0, fmt.Errorf("SET type_name: %w", err)
	}

	m.amount.GetData()[0] = amount
	m.originBalanceOld.GetData()[0] = originBalanceOld
	m.destinationBalanceOld.GetData()[0] = destinationBalanceOld

	if err := m.session.Run(); err != nil {
		return 0, 0, fmt.Errorf("RUN ONNX model: %w", err)
	}

	labels := m.label.GetData()
	probabilities := m.probabilities.GetData()
	if len(labels) != 1 || len(probabilities) != 2 {
		return 0, 0, fmt.Errorf("Unexpected output sizes: labels=%d probabilities=%d",
			len(labels),
			len(probabilities),
		)
	}

	return labels[0], probabilities[1], nil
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

// BatchPredict predicts each transaction and returns results in the same order
func (m *FraudModel) BatchPredict(rows []TransactionFeatures) ([]Prediction, error) {
	predictions := make([]Prediction, 0, len(rows))

	for i, row := range rows {
		label, probability, err := m.Predict(
			row.TypeName,
			row.Amount,
			row.OriginBalanceOld,
			row.DestinationBalanceOld,
		)
		if err != nil {
			return nil, fmt.Errorf("predict row %d: %w", i, err)
		}

		predictions = append(predictions, Prediction{
			Label:             label,
			Class1Probability: probability,
		})
	}

	return predictions, nil
}

// InitializeRuntime takes in the libonnxruntime.so path and intializes the environment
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
