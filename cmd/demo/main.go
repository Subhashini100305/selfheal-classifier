package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"selfheal/internal/classifier"
)

func main() {
	input := classifier.IncidentInput{
		DetectionEvent: classifier.DetectionEvent{
			PodName:         "checkoutservice-abc123",
			Namespace:       "default",
			ContainerName:   "checkoutservice",
			RestartCount:    5,
			OwnerDeployment: "checkoutservice",
			Timestamp:       time.Now(),
		},
		Logs: `
panic: failed to connect to payment service
goroutine 1 [running]:
main.startApplication()
`,
		Events: []string{
			"Back-off restarting failed container",
			"Container terminated with exit code 2",
		},
	}

	claudeClassifier, err :=
		classifier.NewClaudeClassifier()

	if err != nil {
		log.Fatal(err)
	}

	var c classifier.Classifier = claudeClassifier

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)

	defer cancel()

	proposal, err := c.Classify(
		ctx,
		input,
	)

	if err != nil {
		log.Fatal(err)
	}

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
		log.Fatal(err)
	}

	fmt.Println(string(out))

	switch result.Decision {

	case classifier.DecisionAutomate:

		log.Printf(
			"Approved for automation: %s",
			result.Output.RecommendedAction,
		)

	case classifier.DecisionEscalate:

		log.Printf(
			"Automatic remediation blocked; escalate to human: %s",
			result.Output.Reasoning,
		)

	case classifier.DecisionFallbackMiss:

		log.Fatalf(
			"Classifier proposal rejected: %s",
			result.Reason,
		)

	default:

		log.Fatalf(
			"Unknown validation decision: %s",
			result.Decision,
		)
	}
}