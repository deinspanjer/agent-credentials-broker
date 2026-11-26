package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"

	op "github.com/1password/onepassword-sdk-go"
)

const onePasswordTokenWorker = "--internal-onepassword-token-read"

type onePasswordTokenInput struct {
	Token []byte
	Refs  []string
}

type onePasswordTokenOutput struct {
	Values  map[string]string `json:"values,omitempty"`
	Failure storeFailure      `json:"failure,omitempty"`
}

func (onePasswordSDK) token(ctx context.Context, token []byte, refs []string) (map[string]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, opReadFailed
	}
	return readOnePasswordTokenViaWorker(ctx, exe, token, refs)
}

// The SDK retains its client configuration until a finalizer runs. Exit the
// worker after this batch so its core and token do not outlive the unlock.
func readOnePasswordTokenViaWorker(ctx context.Context, exe string, token []byte, refs []string) (map[string]string, error) {
	payload, err := json.Marshal(onePasswordTokenInput{Token: token, Refs: refs})
	if err != nil {
		return nil, opReadFailed
	}
	defer clear(payload)
	cmd := exec.CommandContext(ctx, exe, onePasswordTokenWorker)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = io.Discard
	output, err := cmd.Output()
	defer clear(output)
	var result onePasswordTokenOutput
	if err != nil || json.Unmarshal(output, &result) != nil {
		clear(result.Values)
		return nil, opReadFailed
	}
	if result.Failure != "" {
		clear(result.Values)
		return nil, allowedOnePasswordWorkerFailure(result.Failure)
	}
	return result.Values, nil
}

func allowedOnePasswordWorkerFailure(failure storeFailure) storeFailure {
	switch failure {
	case opTokenRejected, opReferenceFailed, opRateLimited:
		return failure
	default:
		return opReadFailed
	}
}

func runOnePasswordTokenWorker(in, out *os.File) int {
	for _, file := range []*os.File{in, out} {
		info, err := file.Stat()
		if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return 64
		}
	}
	return serveOnePasswordTokenPipe(in, out, func(ctx context.Context, token []byte, refs []string) (map[string]string, error) {
		return onePasswordResolve(ctx, false, op.WithServiceAccountToken(string(token)), refs)
	})
}

func serveOnePasswordTokenPipe(in io.Reader, out io.Writer,
	resolve func(context.Context, []byte, []string) (map[string]string, error)) int {
	var input onePasswordTokenInput
	defer func() { clear(input.Token) }()
	d := json.NewDecoder(io.LimitReader(in, 2<<20))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF || len(input.Token) > 4096 ||
		!validOnePasswordToken(input.Token) || len(input.Refs) == 0 {
		return 64
	}
	for _, ref := range input.Refs {
		if !validOnePasswordReference(ref) {
			return 64
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	values, err := resolve(ctx, input.Token, input.Refs)
	defer clear(values)
	if err == nil {
		for _, value := range values {
			if bytes.Equal(input.Token, []byte(value)) {
				err = opReadFailed
				break
			}
		}
	}
	result := onePasswordTokenOutput{Values: values}
	if err != nil {
		cause, _ := err.(storeFailure)
		result = onePasswordTokenOutput{Failure: allowedOnePasswordWorkerFailure(cause)}
	}
	if json.NewEncoder(out).Encode(result) != nil {
		return 74
	}
	return 0
}
