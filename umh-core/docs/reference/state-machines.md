# State Machines

**State machines are the core orchestration mechanism in UMH Core.** Every component is managed by a finite state machine (FSM) with clearly defined states and transitions. This provides predictable, observable behavior and enables reliable error handling and recovery.

## How It Works

This page covers Redpanda, the Container and Agent Monitors and the Topic Browser. The states of bridges, stand-alone flows and stream processors are in [Bridge states](../usage/data-flows/bridges.md#bridge-states), [Stand-alone flow states](../usage/data-flows/stand-alone-flow.md#stand-alone-flow-states) and [Stream processor states](../usage/data-flows/stream-processor.md#stream-processor-states).

Each component inherits lifecycle states (`to_be_created`, `creating`, `removing`, `removed`) and adds operational states specific to its function. The Agent continuously reconciles desired vs actual state, triggering appropriate transitions based on observed conditions.

## 1 — Redpanda Service

| State           | What it means                                                                         | How it is entered                                     | How it leaves                                                                        |
| --------------- | ------------------------------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------ |
| **stopped**     | `redpanda` process not running.                                                       | *stop\_done* from **stopping**, or initial create.    | *start* → **starting**                                                               |
| *starting*      | S6 launching broker; health checks pending.                                           | *start* event from **stopped**.                       | *start\_done* → **idle**<br>*start\_failed* → **stopped**                            |
| **idle**        | Broker healthy, **no data for 30 s** (default idle window).                           | *start\_done* or *no\_data\_timeout* from **active**. | *data\_received* → **active**<br>*degraded* → **degraded**<br>*stop* → **stopping**  |
| **active**      | Broker healthy & `BytesIn/OutPerSec` > 0.                                             | *data\_received* from **idle**.                       | *no\_data\_timeout* → **idle**<br>*degraded* → **degraded**<br>*stop* → **stopping** |
| ⚠️ **degraded** | Broker running but ≥1 health‑check failing (`disk-space-low`, `cpu-saturated`, etc.). | *degraded* from **idle/active**.                      | *recovered* → **idle**<br>*stop* → **stopping**                                      |
| *stopping*      | Graceful shutdown (draining clients).                                                 | *stop* from any running state.                        | *stop\_done* → **stopped**                                                           |

---

## 2 — Container Monitor

| State                | Meaning                                    | Enter trigger                                                    | Exit trigger                                       |
| -------------------- | ------------------------------------------ | ---------------------------------------------------------------- | -------------------------------------------------- |
| **active**           | CPU < 85 %, RAM < 90 %, Disk < 90 %.       | *metrics\_all\_ok* after monitor start **or** from **degraded**. | *metrics\_not\_ok* → **degraded**                  |
| ⚠️ **degraded**      | One of the above limits breached for 15 s. | *metrics\_not\_ok*                                               | *metrics\_all\_ok* → **active**                    |
| monitoring\_stopped  | Watchdog disabled.                         | *stop\_monitoring\_done*                                         | *start\_monitoring* → monitoring\_starting         |
| monitoring\_starting | Monitor service booting.                   | *start\_monitoring*                                              | *start\_monitoring\_done* → **degraded** (initial) |
| monitoring\_stopping | Monitor shutting down.                     | *stop\_monitoring*                                               | *stop\_monitoring\_done* → monitoring\_stopped     |

---

## 3 — Agent Monitor

| State                | Meaning                                      | Enter                    | Exit                                               |
| -------------------- | -------------------------------------------- | ------------------------ | -------------------------------------------------- |
| **active**           | Agent connected & internal tasks OK.         | *metrics\_all\_ok*       | *metrics\_not\_ok* → **degraded**                  |
| ⚠️ **degraded**      | Cloud unreachable / auth error / task panic. | *metrics\_not\_ok*       | *metrics\_all\_ok* → **active**                    |
| monitoring\_stopped  | Agent health monitor off.                    | *stop\_monitoring\_done* | *start\_monitoring* → monitoring\_starting         |
| monitoring\_starting | Starting health checks.                      | *start\_monitoring*      | *start\_monitoring\_done* → **degraded** (initial) |
| monitoring\_stopping | Halting checks.                              | *stop\_monitoring*       | *stop\_monitoring\_done* → monitoring\_stopped     |

---

## 4 — Topic Browser Service

The Topic Browser service manages real-time topic discovery and caching.

| State | Description | Enter Trigger | Exit Trigger |
|-------|-------------|---------------|--------------|
| **stopped** | Service not running | Initial state or *stop_done* | *start* → **starting** |
| *starting* | Service initialization | *start* | *benthos_started* → **starting_benthos** |
| *starting_benthos* | Benthos starting | *benthos_started* | *redpanda_started* → **starting_redpanda** |
| *starting_redpanda* | Redpanda connection | *redpanda_started* | *start_done* → **idle** |
| **idle** | Healthy, no active data | *start_done* or *recovered* | *data_received* → **active** |
| **active** | Processing topic data | *data_received* | *no_data_timeout* → **idle** |
| ⚠️ **degraded_benthos** | Benthos degraded | *benthos_degraded* | *recovered* → **idle** |
| ⚠️ **degraded_redpanda** | Redpanda degraded | *redpanda_degraded* | *recovered* → **idle** |
| *stopping* | Graceful shutdown | *stop* | *stop_done* → **stopped** |

**Default:** Active (runs automatically)  
**Transitions:** idle ↔ active based on topic activity  
**Recovery:** Automatic from degraded states when underlying services recover

---

### Quick Defaults

| Parameter              | Default | Source Const / Env     |
| ---------------------- | ------- | ---------------------- |
| Idle window (Redpanda) | 30 s    | `REDPANDA_IDLE_WINDOW` |
| Container CPU limit    | 85 %    | `CONTAINER_CPU_LIMIT`  |
| Container RAM limit    | 90 %    | `CONTAINER_RAM_LIMIT`  |
| Container Disk limit   | 90 %    | `CONTAINER_DISK_LIMIT` |