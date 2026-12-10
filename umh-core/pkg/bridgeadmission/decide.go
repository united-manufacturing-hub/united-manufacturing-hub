// Copyright 2025 UMH Systems GmbH
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package bridgeadmission decides whether umh-core may create a bridge.
//
// A bridge is admitted only when CPU, memory and disk are proven healthy and the
// bridge limit is not reached. The one exception is the emergency setting Turn off
// bridge admission (agent.enableResourceLimitBlocking: false). While it is false,
// every bridge is admitted.
// Decide applies the rules top to bottom.
package bridgeadmission

import (
	"fmt"
	"strings"
)

// BridgesPerCore is how many bridges each CPU core may run once
// redpandaReservedCores are set aside. docs/usage/data-flows/bridges-do-not-start.md
// documents this figure.
const BridgesPerCore = 5

// redpandaReservedCores is the CPU, in cores, that the bridge limit leaves to
// Redpanda.
const redpandaReservedCores = 1

// AdmissionOffReason is why the instance shows as degraded while bridge
// admission is off.
const AdmissionOffReason = "Bridge admission is off (agent.enableResourceLimitBlocking: false). New bridges start without waiting for healthy CPU, memory and disk, and without the bridge limit. To turn it back on, set agent.enableResourceLimitBlocking: true in the instance's Config File."

// refusalOpening starts the reason of a resource that gave a Refusal.
const refusalOpening = "Cannot start a new bridge: "

const emergencyHint = "In an emergency, you can start bridges anyway with the emergency setting Turn off bridge admission: set agent.enableResourceLimitBlocking: false in the instance's Config File. It takes effect without a restart. While it is false, the instance shows as degraded. Set it back to true once the resource problem is fixed."

// Health is what the caller knows about one resource.
type Health int

const (
	Unproven Health = iota
	Healthy
	Degraded
)

// Resource is the health of one resource and the message explaining it.
// Message may be empty. For Unproven it says why the health is not known.
type Resource struct {
	Health  Health
	Message string
	// Refusal names the cause and what to do when a bridge waits for this
	// degraded resource. When set, the reason is "Cannot start a new bridge: "
	// followed by it, instead of "<resource> degraded: <Message>".
	Refusal string
}

type Input struct {
	EnableResourceLimitBlocking bool

	CPU    Resource
	Memory Resource
	Disk   Resource

	// Created counts the other bridges umh-core has already created, running
	// or stopped, and is not removing.
	Created int
	// WaitingBefore counts the bridges not created yet that config.yaml lists
	// before this one.
	WaitingBefore int

	// Cores is how many CPU cores the container may use: its CPU limit, or
	// every core of the host when it has none. Zero means not measured yet.
	Cores float64
}

// Cause names why a bridge must wait.
type Cause int

const (
	None Cause = iota
	NotProven
	CPU
	Memory
	Disk
	BridgeLimit
)

// Decision is the result of Decide. The zero Decision admits the bridge.
type Decision struct {
	// Cause is why the bridge must wait. None admits it.
	Cause  Cause
	Reason string
	// Detail is Reason without the opening that says a bridge cannot start,
	// for a message that names the bridge first. Without such an opening it
	// equals Reason.
	Detail string
	// MaxBridges is how many bridges this instance may have, or nil when
	// Decide returned before computing it.
	MaxBridges *int
}

// Admitted reports whether the bridge may be created.
func (d Decision) Admitted() bool {
	return d.Cause == None
}

// Message is the reason the bridge waits, with the emergency hint. It is empty
// when the bridge is admitted.
func (d Decision) Message() string {
	if d.Admitted() {
		return ""
	}

	return withEmergencyHint(d.Reason)
}

// DetailMessage is Detail with the emergency hint. It is empty when the bridge
// is admitted.
func (d Decision) DetailMessage() string {
	if d.Admitted() {
		return ""
	}

	return withEmergencyHint(d.Detail)
}

func withEmergencyHint(reason string) string {
	if strings.HasSuffix(reason, ".") {
		return reason + " " + emergencyHint
	}

	return reason + ". " + emergencyHint
}

// Decide returns whether a bridge may be created.
func Decide(in Input) Decision {
	if !in.EnableResourceLimitBlocking {
		return Decision{}
	}

	for _, res := range in.resourcesInRefusalOrder() {
		if res.Health == Degraded {
			if res.Refusal != "" {
				return Decision{Cause: res.cause, Reason: refusalOpening + res.Refusal, Detail: res.Refusal}
			}

			return refuse(res.cause, res.degradedReason())
		}
	}

	for _, res := range in.resourcesInRefusalOrder() {
		if res.Health == Unproven {
			return refuse(NotProven, res.unprovenReason())
		}
	}

	if in.Cores <= 0 {
		return refuse(NotProven, "Resource health not proven yet: CPU cores not measured yet")
	}

	maxBridges := int(max(in.Cores-redpandaReservedCores, 0) * BridgesPerCore)
	if in.Created+in.WaitingBefore >= maxBridges {
		d := refuse(BridgeLimit, fmt.Sprintf("Cannot create bridge - limit exceeded (%d bridges maximum with %.1f CPU cores, %d core reserved for Redpanda)", maxBridges, in.Cores, redpandaReservedCores))
		d.MaxBridges = &maxBridges

		return d
	}

	return Decision{MaxBridges: &maxBridges}
}

func refuse(cause Cause, reason string) Decision {
	return Decision{Cause: cause, Reason: reason, Detail: reason}
}

type namedResource struct {
	Resource

	name  string
	cause Cause
}

func (in Input) resourcesInRefusalOrder() []namedResource {
	return []namedResource{
		{Resource: in.CPU, name: "CPU", cause: CPU},
		{Resource: in.Memory, name: "Memory", cause: Memory},
		{Resource: in.Disk, name: "Disk", cause: Disk},
	}
}

func (r namedResource) degradedReason() string {
	if r.Message == "" {
		return r.name + " resources degraded"
	}

	return r.name + " degraded: " + r.Message
}

func (r namedResource) unprovenReason() string {
	if r.Message == "" {
		return "Resource health not proven yet"
	}

	return "Resource health not proven yet: " + r.Message
}
