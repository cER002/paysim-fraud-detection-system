package onnx

import (
	"fmt"

	ort "github.com/yalue/onnxruntime_go"
)

// InitializeRuntime takes in the libonnxruntime.so path and initializes the environment
// it should be called before any model or prediction
func InitializeRuntime(sharedLibraryPath string) error {
	if sharedLibraryPath == "" {
		return fmt.Errorf("ONNXRUNTIME_LIB is not set")
	}

	ort.SetSharedLibraryPath(sharedLibraryPath)

	if err := ort.InitializeEnvironment(); err != nil {
		return fmt.Errorf("initialize ONNX environment: %w", err)
	}

	return nil
}

// ShutdownRuntime destroys the current global environment
// it should be called after every model is cleaned up
func ShutdownRuntime() error {
	if err := ort.DestroyEnvironment(); err != nil {
		return fmt.Errorf("shut down the ONNX environment: %w", err)
	}

	return nil
}
