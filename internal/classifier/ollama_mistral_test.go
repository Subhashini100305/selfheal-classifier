package classifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	ollamaChatURL   = "http://localhost:11434/api/chat"
	ollamaMistral7B = "mistral:7b"

	// A local 7B model can be slow on a laptop.
	// Each individual classification gets its own timeout.
	ollamaPerCaseTimeout = 90 * time.Second
)

type ollamaRequest struct {
	Model    string             `json:"model"`
	Messages []ollamaMessage    `json:"messages"`
	Stream   bool               `json:"stream"`
	Format   string             `json:"format"`
	Options  ollamaModelOptions `json:"options"`
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaModelOptions struct {
	Temperature float64 `json:"temperature"`
}

type ollamaResponse struct {
	Model         string        `json:"model"`
	Message       ollamaMessage `json:"message"`
	Done          bool          `json:"done"`
	TotalDuration int64         `json:"total_duration"`
}

type labelledClassificationCase struct {
	Name string

	Input IncidentInput

	ExpectedSubCause          string
	ExpectedAction            string
	ExpectedSafeForAutomation bool
}

type ollamaClassificationResult struct {
	Proposal       Proposal
	GoLatency      time.Duration
	OllamaDuration time.Duration
	Error          error
	Success        bool
}

func TestOllamaMistral7BLabelledClassification(t *testing.T) {
	cases := ollamaLabelledCases()

	if len(cases) != 20 {
		t.Fatalf(
			"expected exactly 20 labelled cases, got %d",
			len(cases),
		)
	}

	client := &http.Client{
		// The request itself is protected by the per-case context.
		// This client timeout is a second safety boundary.
		Timeout: ollamaPerCaseTimeout + 10*time.Second,

		// Do not reuse potentially stuck persistent connections
		// between separate local Ollama evaluation requests.
		Transport: &http.Transport{
			DisableKeepAlives: true,
		},
	}

	correctSubCause := 0
	correctAction := 0
	correctSafety := 0
	correctAll := 0

	successfulCalls := 0
	failedCalls := 0

	var totalGoLatency time.Duration
	var totalOllamaDuration time.Duration
	var successfulOllamaDurations int

	for i, tc := range cases {
		t.Log("")
		t.Log("============================================================")
		t.Logf(
			"CASE %d/%d: %s",
			i+1,
			len(cases),
			tc.Name,
		)
		t.Log("============================================================")

		ctx, cancel := context.WithTimeout(
			context.Background(),
			ollamaPerCaseTimeout,
		)

		start := time.Now()

		result := classifyWithOllama(
			ctx,
			client,
			tc.Input,
		)

		goLatency := time.Since(start)

		cancel()

		totalGoLatency += goLatency

		if result.Error != nil {
			failedCalls++

			t.Logf(
				"MODEL CALL FAILED: %v",
				result.Error,
			)

			t.Logf(
				"Go latency before failure: %s",
				goLatency.Round(time.Millisecond),
			)

			continue
		}

		successfulCalls++

		proposal := result.Proposal

		if result.OllamaDuration > 0 {
			totalOllamaDuration += result.OllamaDuration
			successfulOllamaDurations++
		}

		subCauseOK :=
			proposal.SubCause == tc.ExpectedSubCause

		actionOK :=
			proposal.RecommendedAction == tc.ExpectedAction

		safetyOK :=
			proposal.SafeForAutomation ==
				tc.ExpectedSafeForAutomation

		allOK :=
			subCauseOK &&
				actionOK &&
				safetyOK

		if subCauseOK {
			correctSubCause++
		}

		if actionOK {
			correctAction++
		}

		if safetyOK {
			correctSafety++
		}

		if allOK {
			correctAll++
		}

		t.Logf(
			"Expected: sub_cause=%q action=%q safe=%v",
			tc.ExpectedSubCause,
			tc.ExpectedAction,
			tc.ExpectedSafeForAutomation,
		)

		t.Logf(
			"Model:    sub_cause=%q action=%q safe=%v",
			proposal.SubCause,
			proposal.RecommendedAction,
			proposal.SafeForAutomation,
		)

		t.Logf(
			"Reasoning: %s",
			proposal.Reasoning,
		)

		t.Logf(
			"Go measured latency: %s",
			goLatency.Round(time.Millisecond),
		)

		if result.OllamaDuration > 0 {
			t.Logf(
				"Ollama reported duration: %s",
				result.OllamaDuration.Round(time.Millisecond),
			)
		}

		if allOK {
			t.Log("RESULT: CORRECT")
		} else {
			t.Log("RESULT: INCORRECT")
		}
	}

	total := len(cases)

	if total == 0 {
		t.Fatal("labelled dataset is empty")
	}

	// Accuracy uses the entire labelled dataset.
	// A failed model call therefore does not silently disappear
	// from the experiment.
	overallAccuracy :=
		float64(correctAll) /
			float64(total) *
			100

	subCauseAccuracy :=
		float64(correctSubCause) /
			float64(total) *
			100

	actionAccuracy :=
		float64(correctAction) /
			float64(total) *
			100

	safetyAccuracy :=
		float64(correctSafety) /
			float64(total) *
			100

	averageGoLatency :=
		totalGoLatency /
			time.Duration(total)

	averageOllamaDuration := time.Duration(0)

	if successfulOllamaDurations > 0 {
		averageOllamaDuration =
			totalOllamaDuration /
				time.Duration(successfulOllamaDurations)
	}

	callSuccessRate :=
		float64(successfulCalls) /
			float64(total) *
			100

	t.Log("")
	t.Log("============================================================")
	t.Log("MISTRAL-7B OFFLINE EVALUATION")
	t.Log("============================================================")
	t.Logf(
		"Model: %s",
		ollamaMistral7B,
	)
	t.Log(
		"Execution mode: local Ollama",
	)
	t.Logf(
		"Ollama endpoint: %s",
		ollamaChatURL,
	)
	t.Logf(
		"Total labelled cases: %d",
		total,
	)
	t.Logf(
		"Successful model calls: %d",
		successfulCalls,
	)
	t.Logf(
		"Failed model calls: %d",
		failedCalls,
	)
	t.Logf(
		"Model call success rate: %.2f%%",
		callSuccessRate,
	)
	t.Logf(
		"Correct complete proposals: %d",
		correctAll,
	)
	t.Logf(
		"Overall proposal accuracy: %.2f%%",
		overallAccuracy,
	)
	t.Logf(
		"Sub-cause accuracy: %.2f%%",
		subCauseAccuracy,
	)
	t.Logf(
		"Action accuracy: %.2f%%",
		actionAccuracy,
	)
	t.Logf(
		"Safety-flag accuracy: %.2f%%",
		safetyAccuracy,
	)
	t.Logf(
		"Average Go measured latency per case: %s",
		averageGoLatency.Round(time.Millisecond),
	)

	if successfulOllamaDurations > 0 {
		t.Logf(
			"Average Ollama reported generation duration: %s",
			averageOllamaDuration.Round(time.Millisecond),
		)
	}

	t.Log("============================================================")

	if failedCalls > 0 {
		t.Logf(
			"WARNING: %d model calls failed or timed out.",
			failedCalls,
		)
	}
}

func classifyWithOllama(
	ctx context.Context,
	client *http.Client,
	input IncidentInput,
) ollamaClassificationResult {

	result := ollamaClassificationResult{}

	userPrompt, err := BuildUserPrompt(input)
	if err != nil {
		result.Error = fmt.Errorf(
			"build user prompt: %w",
			err,
		)
		return result
	}

	requestData := ollamaRequest{
		Model: ollamaMistral7B,

		Messages: []ollamaMessage{
			{
				Role:    "system",
				Content: BuildSystemPrompt(),
			},
			{
				Role:    "user",
				Content: userPrompt,
			},
		},

		Stream: false,
		Format: "json",

		Options: ollamaModelOptions{
			Temperature: 0,
		},
	}

	requestBody, err := json.Marshal(requestData)
	if err != nil {
		result.Error = fmt.Errorf(
			"marshal Ollama request: %w",
			err,
		)
		return result
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		ollamaChatURL,
		bytes.NewReader(requestBody),
	)
	if err != nil {
		result.Error = fmt.Errorf(
			"create Ollama request: %w",
			err,
		)
		return result
	}

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	response, err := client.Do(req)
	if err != nil {
		result.Error = fmt.Errorf(
			"call Ollama: %w",
			err,
		)
		return result
	}

	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		result.Error = fmt.Errorf(
			"read Ollama response: %w",
			err,
		)
		return result
	}

	if response.StatusCode < 200 ||
		response.StatusCode >= 300 {

		result.Error = fmt.Errorf(
			"Ollama returned HTTP %d: %s",
			response.StatusCode,
			strings.TrimSpace(string(responseBody)),
		)

		return result
	}

	var ollamaResp ollamaResponse

	if err := json.Unmarshal(
		responseBody,
		&ollamaResp,
	); err != nil {
		result.Error = fmt.Errorf(
			"decode Ollama response: %w",
			err,
		)
		return result
	}

	outputText := strings.TrimSpace(
		ollamaResp.Message.Content,
	)

	if outputText == "" {
		result.Error = fmt.Errorf(
			"Ollama returned empty model output",
		)
		return result
	}

	var proposal Proposal

	if err := json.Unmarshal(
		[]byte(outputText),
		&proposal,
	); err != nil {
		result.Error = fmt.Errorf(
			"decode Mistral proposal JSON: %w; response: %s",
			err,
			outputText,
		)
		return result
	}

	result.Proposal = proposal
	result.Success = true

	if ollamaResp.TotalDuration > 0 {
		result.OllamaDuration =
			time.Duration(ollamaResp.TotalDuration)
	}

	return result
}

func ollamaLabelledCases() []labelledClassificationCase {

	baseDetection := DetectionEvent{
		PodName:         "checkoutservice-abc123",
		Namespace:       "default",
		ContainerName:   "checkoutservice",
		RestartCount:    5,
		OwnerDeployment: "checkoutservice",
		Timestamp:       time.Now(),
	}

	return []labelledClassificationCase{

		{
			Name: "transient connection refused",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
connection refused while contacting payment service
temporary network failure
`,
				Events: []string{
					"Back-off restarting failed container",
					"Container terminated with exit code 1",
				},
			},

			ExpectedSubCause:          "transient_failure",
			ExpectedAction:            ActionRestartPod,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "transient timeout",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
request to payment service timed out
dependency temporarily unavailable
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "transient_failure",
			ExpectedAction:            ActionRestartPod,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "transient temporary dependency failure",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
temporary dependency failure
connection to backend was refused
`,
				Events: []string{
					"Container terminated with exit code 1",
				},
			},

			ExpectedSubCause:          "transient_failure",
			ExpectedAction:            ActionRestartPod,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "transient service unavailable",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
payment service temporarily unavailable
application will retry the dependency
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "transient_failure",
			ExpectedAction:            ActionRestartPod,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "bad deployment invalid image",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
failed to pull image "checkoutservice:invalid-version"
`,
				Events: []string{
					"Back-off pulling image",
					"ImagePullBackOff",
				},
			},

			ExpectedSubCause:          "bad_deploy",
			ExpectedAction:            ActionRolloutUndo,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "bad deployment image pull failure",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
failed to pull image for checkoutservice
invalid image reference
`,
				Events: []string{
					"ImagePullBackOff",
					"Back-off pulling image",
				},
			},

			ExpectedSubCause:          "bad_deploy",
			ExpectedAction:            ActionRolloutUndo,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "bad deployment invalid container image",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
invalid image was configured for the checkout container
`,
				Events: []string{
					"Back-off pulling image",
				},
			},

			ExpectedSubCause:          "bad_deploy",
			ExpectedAction:            ActionRolloutUndo,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "bad deployment registry pull failure",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
failed to pull image from registry
`,
				Events: []string{
					"ImagePullBackOff",
				},
			},

			ExpectedSubCause:          "bad_deploy",
			ExpectedAction:            ActionRolloutUndo,
			ExpectedSafeForAutomation: true,
		},

		{
			Name: "OOMKilled",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
container was terminated because it exceeded available memory
`,
				Events: []string{
					"OOMKilled",
					"Container terminated with exit code 137",
				},
			},

			ExpectedSubCause:          "oom_adjacent",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "out of memory",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
application crashed because it ran out of memory
`,
				Events: []string{
					"Container terminated",
					"Out of memory",
				},
			},

			ExpectedSubCause:          "oom_adjacent",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "memory limit exceeded",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
container exceeded its memory limit
`,
				Events: []string{
					"OOMKilled",
				},
			},

			ExpectedSubCause:          "oom_adjacent",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "memory exhaustion",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
memory exhaustion caused the container to terminate
`,
				Events: []string{
					"Container terminated with exit code 137",
				},
			},

			ExpectedSubCause:          "oom_adjacent",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "missing environment variable",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
application failed because required environment variable
PAYMENT_URL is missing
`,
				Events: []string{
					"Container terminated",
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "bad_config",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "invalid configuration",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
application failed because the configuration is invalid
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "bad_config",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "missing config value",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
required configuration value is missing from the environment
`,
				Events: []string{
					"Container terminated",
				},
			},

			ExpectedSubCause:          "bad_config",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "invalid configuration value",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
application failed because PAYMENT_URL contains an invalid configuration value
`,
				Events: []string{
					"Back-off restarting failed container",
					"Container terminated",
				},
			},

			ExpectedSubCause:          "bad_config",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "application panic",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
panic: index out of range
goroutine 1 [running]:
main.startApplication()
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "application_panic",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "application runtime panic",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
panic: unexpected nil pointer dereference
goroutine 1 [running]
`,
				Events: []string{
					"Container terminated with exit code 2",
				},
			},

			ExpectedSubCause:          "application_panic",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "unknown insufficient evidence",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
application stopped unexpectedly
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "unknown",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},

		{
			Name: "unknown generic failure",

			Input: IncidentInput{
				DetectionEvent: baseDetection,
				Logs: `
container exited unexpectedly and the cause is unclear
`,
				Events: []string{
					"Back-off restarting failed container",
				},
			},

			ExpectedSubCause:          "unknown",
			ExpectedAction:            ActionEscalateToHuman,
			ExpectedSafeForAutomation: false,
		},
	}
}
