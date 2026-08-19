# SAGE-K8s — Kubernetes Self-Healing Controller

SAGE-K8s is a Kubernetes self-healing controller designed to detect and handle common `CrashLoopBackOff` incidents automatically.

The system collects information such as logs and Kubernetes events, classifies the incident, checks whether the proposed action is safe, and then performs a limited set of remediation actions. If the issue cannot be safely handled automatically, it is escalated for human intervention.

## Problem

Kubernetes applications can enter `CrashLoopBackOff` for different reasons, such as:

* Application crashes
* Bad deployments
* Transient failures
* Configuration problems
* Out-of-memory related issues

Handling these incidents manually can increase the time required to recover the application.

SAGE-K8s aims to automate the recovery of incidents that are considered safe while avoiding unsafe automated changes.

## How It Works

The system first detects a `CrashLoopBackOff` incident and collects relevant information from the Kubernetes environment, including logs and events.

The incident is then classified into a specific failure category. The proposed remediation is not directly executed. Instead, it is passed through a deterministic safety validator.

The validator checks whether the proposed action is allowed for that type of incident and whether the target resource is valid.

If the action is safe, the system performs the remediation and checks whether the application has recovered. If recovery is unsuccessful, the system can roll back the change. Incidents that are unsafe or unclear are escalated instead of being automatically modified.

## Remediation Actions

The system currently uses a restricted set of remediation actions:

* `restart_pod`
* `rollout_undo`

These actions are intentionally limited so that the system does not perform arbitrary Kubernetes operations.

## Safety Validation

A major part of SAGE-K8s is the deterministic safety validation layer.

The classifier can propose:

* Failure sub-cause
* Recommended action
* Target resource
* Safety decision
* Reasoning

The validator then checks the proposal against predefined rules before allowing an action to be executed.

For example:

* `transient_failure` → `restart_pod`
* `bad_deploy` → `rollout_undo`
* `bad_config` → human escalation
* `oom_adjacent` → human escalation
* `application_panic` → human escalation unless clearly transient
* `unknown` → human escalation

This prevents the classifier from directly deciding which Kubernetes operation is executed.

## Monitoring and Evaluation

The project uses monitoring and controlled failure injection to evaluate the self-healing process.

The main evaluation metrics include:

* Time-to-Detect (TTD)
* Time-to-Mitigate (TTM)
* Recovery success rate
* Rollback rate
* Classifier inference latency
* Cluster convergence time
* False accepts
* False rejects

Prometheus and Grafana are used for monitoring, while Chaos Mesh is used for controlled failure injection.

## Technology Stack

* Go
* Kubernetes
* Kubebuilder
* Docker
* k3s
* Chaos Mesh
* Prometheus
* Grafana
* LLM-based incident classification

## Project Structure

```text
SAGE-K8s/
├── cmd/
├── internal/
│   ├── classifier/
│   ├── metrics/
│   └── ...
├── config/
├── test/
├── go.mod
├── go.sum
└── README.md
```

## Key Contribution

The main focus of SAGE-K8s is to explore whether a constrained and safety-validated self-healing mechanism can automatically handle Kubernetes failures while preventing unsafe remediation actions.

The project separates incident classification from the actual execution of Kubernetes operations, allowing automated recovery while keeping safety checks in place.

## Team Project

SAGE-K8s was developed as a final-year team project.
