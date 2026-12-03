package onnx

import (
	"math"
	"os"
	"testing"
)

func TestBatchPredict(t *testing.T) {
	runtimePath := os.Getenv("ONNXRUNTIME_LIB")
	modelPath := os.Getenv("ONNX_MODEL_PATH")
	if runtimePath == "" || modelPath == "" {
		t.Skip("set ONNXRUNTIME_LIB and ONNX_MODEL_PATH to run this test")
	}

	if err := InitializeRuntime(runtimePath); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := ShutdownRuntime(); err != nil {
			t.Error(err)
		}
	}()

	model, err := NewFraudModel(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := model.Close(); err != nil {
			t.Error(err)
		}
	}()

	rows := []TransactionFeatures{
		{
			TypeName:              "TRANSFER",
			Amount:                850002.52,
			OriginBalanceOld:      850002.52,
			DestinationBalanceOld: 0,
		},
		{
			TypeName:              "PAYMENT",
			Amount:                100,
			OriginBalanceOld:      500,
			DestinationBalanceOld: 700,
		},
	}

	batch, err := model.BatchPredict(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch) != len(rows) {
		t.Fatalf("got %d predictions, want %d", len(batch), len(rows))
	}

	wantLabels := []int64{1, 0}
	wantProbabilities := []float32{0.92, 0}

	for i, prediction := range batch {
		if prediction.Label != wantLabels[i] {
			t.Errorf("prediction %d label = %d, want %d",
				i, prediction.Label, wantLabels[i])
		}

		if difference := math.Abs(float64(prediction.Class1Probability - wantProbabilities[i])); difference > 0.00001 {
			t.Errorf("prediction %d probability = %f, want approximately %f",
				i, prediction.Class1Probability, wantProbabilities[i])
		}
	}
}
