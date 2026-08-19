package main

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"selfheal/internal/metrics"
)

func main() {
	now := time.Now()

	records := []metrics.AuditRecord{
		{
			IncidentID: "incident-1",
			PodName:    "checkoutservice-abc123",
			Namespace:  "default",
			Action:     "restart_pod",

			InjectedAt:      now,
			DetectedAt:      now.Add(5 * time.Second),
			ActionStartedAt: now.Add(10 * time.Second),
			MitigatedAt:     now.Add(45 * time.Second),

			Success:            true,
			RolledBack:         false,
			SafeForAutomation:  true,
			ClassifierDecision: "automate",
			ProposalAccepted:   true,
			ProposalCorrect:    true,
		},
		{
			IncidentID: "incident-2",
			PodName:    "paymentservice-def456",
			Namespace:  "default",
			Action:     "restart_pod",

			InjectedAt:      now.Add(55 * time.Second),
			DetectedAt:      now.Add(1 * time.Minute),
			ActionStartedAt: now.Add(70 * time.Second),
			MitigatedAt:     now.Add(120 * time.Second),

			Success:            false,
			RolledBack:         true,
			SafeForAutomation:  true,
			ClassifierDecision: "automate",
			ProposalAccepted:   true,
			ProposalCorrect:    false,
		},
	}

	summary := metrics.Calculate(records)

	output, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(string(output))
}
