package classifier

import (
	"fmt"
	"strings"
)

var allowedExecutableActions = map[string]struct{}{
	ActionRestartPod:  {},
	ActionRolloutUndo: {},
}

var allowedResponseActions = map[string]struct{}{
	ActionRestartPod:      {},
	ActionRolloutUndo:     {},
	ActionEscalateToHuman: {},
}

var allowedSubCauses = map[string]struct{}{
	"transient_failure": {},
	"bad_deploy":        {},
	"bad_config":        {},
	"application_panic": {},
	"oom_adjacent":      {},
	"unknown":           {},
}

// ValidateProposal validates the LLM's triage result against
// the actual incident that was sent to the classifier.
func ValidateProposal(
	proposal Proposal,
	input IncidentInput,
) ValidationResult {
	normalizeProposal(&proposal)

	if _, ok := allowedSubCauses[proposal.SubCause]; !ok {
		return invalidResult(
			proposal,
			fmt.Sprintf(
				"unsupported sub-cause: %s",
				proposal.SubCause,
			),
		)
	}

	if _, ok := allowedResponseActions[proposal.RecommendedAction]; !ok {
		return invalidResult(
			proposal,
			fmt.Sprintf(
				"recommended action %s is not recognized",
				proposal.RecommendedAction,
			),
		)
	}

	if proposal.Target.Kind == "" {
		return invalidResult(
			proposal,
			"target kind is empty",
		)
	}

	if proposal.Target.Namespace == "" {
		return invalidResult(
			proposal,
			"target namespace is empty",
		)
	}

	if proposal.Target.Name == "" {
		return invalidResult(
			proposal,
			"target name is empty",
		)
	}

	if proposal.Reasoning == "" {
		return invalidResult(
			proposal,
			"reasoning is empty",
		)
	}

	// The model must not redirect the action into another namespace.
	if proposal.Target.Namespace != input.Namespace {
		return invalidResult(
			proposal,
			fmt.Sprintf(
				"target namespace %s does not match incident namespace %s",
				proposal.Target.Namespace,
				input.Namespace,
			),
		)
	}

	if proposal.SafeForAutomation {
		return validateAutomatableProposal(
			proposal,
			input,
		)
	}

	return validateEscalationProposal(
		proposal,
		input,
	)
}

func validateAutomatableProposal(
	proposal Proposal,
	input IncidentInput,
) ValidationResult {
	if _, ok := allowedExecutableActions[proposal.RecommendedAction]; !ok {
		return invalidResult(
			proposal,
			fmt.Sprintf(
				"action %s cannot be automatically executed",
				proposal.RecommendedAction,
			),
		)
	}

	switch proposal.RecommendedAction {
	case ActionRestartPod:
		if proposal.SubCause != "transient_failure" {
			return invalidResult(
				proposal,
				"restart_pod is only automatically allowed for a transient failure",
			)
		}

		if proposal.Target.Kind != "Pod" {
			return invalidResult(
				proposal,
				"restart_pod must target a Pod",
			)
		}

		if proposal.Target.Name != input.PodName {
			return invalidResult(
				proposal,
				fmt.Sprintf(
					"restart target %s does not match detected pod %s",
					proposal.Target.Name,
					input.PodName,
				),
			)
		}

	case ActionRolloutUndo:
		if proposal.SubCause != "bad_deploy" {
			return invalidResult(
				proposal,
				"rollout_undo is only automatically allowed for a bad deployment",
			)
		}

		if proposal.Target.Kind != "Deployment" {
			return invalidResult(
				proposal,
				"rollout_undo must target a Deployment",
			)
		}

		if strings.TrimSpace(input.OwnerDeployment) == "" {
			return invalidResult(
				proposal,
				"incident does not contain an owner deployment",
			)
		}

		if proposal.Target.Name != input.OwnerDeployment {
			return invalidResult(
				proposal,
				fmt.Sprintf(
					"rollout target %s does not match owner deployment %s",
					proposal.Target.Name,
					input.OwnerDeployment,
				),
			)
		}
	}

	return ValidationResult{
		Valid:    true,
		Decision: DecisionAutomate,
		Reason:   "proposal passed automation validation",
		Output:   proposal,
	}
}

func validateEscalationProposal(
	proposal Proposal,
	input IncidentInput,
) ValidationResult {
	if proposal.RecommendedAction != ActionEscalateToHuman {
		return invalidResult(
			proposal,
			"safe_for_automation=false requires escalate_to_human",
		)
	}

	// For escalation, target the affected pod so the human receives
	// the exact incident resource.
	if proposal.Target.Kind != "Pod" {
		return invalidResult(
			proposal,
			"an escalation must identify the affected Pod",
		)
	}

	if proposal.Target.Name != input.PodName {
		return invalidResult(
			proposal,
			fmt.Sprintf(
				"escalation target %s does not match detected pod %s",
				proposal.Target.Name,
				input.PodName,
			),
		)
	}

	return ValidationResult{
		Valid:    true,
		Decision: DecisionEscalate,
		Reason:   "valid triage result; manual escalation required",
		Output:   proposal,
	}
}

func normalizeProposal(proposal *Proposal) {
	proposal.SubCause =
		strings.TrimSpace(proposal.SubCause)

	proposal.RecommendedAction =
		strings.TrimSpace(proposal.RecommendedAction)

	proposal.Target.Kind =
		strings.TrimSpace(proposal.Target.Kind)

	proposal.Target.Namespace =
		strings.TrimSpace(proposal.Target.Namespace)

	proposal.Target.Name =
		strings.TrimSpace(proposal.Target.Name)

	proposal.Reasoning =
		strings.TrimSpace(proposal.Reasoning)
}

func invalidResult(
	proposal Proposal,
	reason string,
) ValidationResult {
	return ValidationResult{
		Valid:    false,
		Decision: DecisionFallbackMiss,
		Reason:   "fallback miss: " + reason,
		Output:   proposal,
	}
}
