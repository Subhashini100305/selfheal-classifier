package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"selfheal/internal/classifier"
)

type testCase struct {
	Name   string
	Logs   string
	Events []string
}

func main() {

	testCases := []testCase{

		{
			Name: "Transient failure",
			Logs: `
connection refused while contacting payment service
temporary network failure
`,
			Events: []string{
				"Back-off restarting failed container",
				"Container terminated with exit code 1",
			},
		},

		{
			Name: "Bad deployment",
			Logs: `
failed to pull image "checkoutservice:invalid-version"
`,
			Events: []string{
				"Back-off pulling image",
				"ImagePullBackOff",
			},
		},

		{
			Name: "OOM failure",
			Logs: `
container was terminated because it exceeded available memory
`,
			Events: []string{
				"OOMKilled",
				"Container terminated with exit code 137",
			},
		},

		{
			Name: "Bad configuration",
			Logs: `
application failed because required environment variable PAYMENT_URL is missing
`,
			Events: []string{
				"Container terminated",
				"Back-off restarting failed container",
			},
		},

		{
			Name: "Application panic",
			Logs: `
panic: failed to connect to payment service
goroutine 1 [running]:
main.startApplication()
`,
			Events: []string{
				"Back-off restarting failed container",
				"Container terminated with exit code 2",
			},
		},

		{
			Name: "Unknown failure",
			Logs: `
application stopped unexpectedly
`,
			Events: []string{
				"Back-off restarting failed container",
			},
		},
	}

	mistralClassifier, err := classifier.NewMistralClassifier()
	if err != nil {
		log.Fatal(err)
	}

	var c classifier.Classifier = mistralClassifier

	for i, tc := range testCases {

		fmt.Println()
		fmt.Println("============================================================")
		fmt.Printf("TEST %d: %s\n", i+1, tc.Name)
		fmt.Println("============================================================")

		input := classifier.IncidentInput{
			DetectionEvent: classifier.DetectionEvent{
				PodName:         "checkoutservice-abc123",
				Namespace:       "default",
				ContainerName:   "checkoutservice",
				RestartCount:    5,
				OwnerDeployment: "checkoutservice",
				Timestamp:       time.Now(),
			},

			Logs:   tc.Logs,
			Events: tc.Events,
		}

		ctx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)

		proposal, err := c.Classify(ctx, input)

		cancel()

		if err != nil {
			log.Printf(
				"Mistral classification failed for %s: %v",
				tc.Name,
				err,
			)
		} else {

			result := classifier.ValidateProposal(
				proposal,
				input,
			)

			out, err := json.MarshalIndent(
				result,
				"",
				"  ",
			)

			if err != nil {
				log.Printf(
					"Could not encode result for %s: %v",
					tc.Name,
					err,
				)
			} else {

				fmt.Println(string(out))

				switch result.Decision {

				case classifier.DecisionAutomate:
					log.Printf(
						"RESULT: AUTOMATE -> %s",
						result.Output.RecommendedAction,
					)

				case classifier.DecisionEscalate:
					log.Printf(
						"RESULT: ESCALATE -> %s",
						result.Output.Reasoning,
					)

				case classifier.DecisionFallbackMiss:
					log.Printf(
						"RESULT: REJECTED -> %s",
						result.Reason,
					)

				default:
					log.Printf(
						"RESULT: UNKNOWN DECISION -> %s",
						result.Decision,
					)
				}
			}
		}

		// Wait one minute before making the next Mistral API request.
		if i < len(testCases)-1 {
			fmt.Println()
			fmt.Println("Waiting 60 seconds before the next Mistral API request...")
			fmt.Println("============================================================")

			time.Sleep(60 * time.Second)
		}
	}

	fmt.Println()
	fmt.Println("============================================================")
	fmt.Println("ALL MISTRAL TESTS COMPLETED")
	fmt.Println("============================================================")
}
