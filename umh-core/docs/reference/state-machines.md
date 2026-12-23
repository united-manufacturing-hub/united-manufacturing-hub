# State Machines

Every component in UMH Core has a state machine: a fixed list of states, and rules for moving between them.

## How It Works

This page covers Redpanda, the Container and Agent Monitors and the Topic Browser. The states of bridges, stand-alone flows and stream processors are in [Bridge states](../usage/data-flows/bridges.md#bridge-states), [Stand-alone flow states](../usage/data-flows/stand-alone-flow.md#stand-alone-flow-states) and [Stream processor states](../usage/data-flows/stream-processor.md#stream-processor-states).

Each component inherits lifecycle states (`to_be_created`, `creating`, `removing`, `removed`) and adds operational states specific to its function. The Agent continuously reconciles desired vs actual state, triggering appropriate transitions based on observed conditions.

## 1 — Redpanda Service

| State           | What it means                                                                         | How it is entered                                     | How it leaves                                                                        |
| --------------- | ------------------------------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------ |
| **stopped**     | `redpanda` process not running.                                                       | *stop\_done* from **stopping**, or initial create.    | *start* → **starting**                                                               |
| *starting*      | S6 launching broker; health checks pending.                                           | *start* event from **stopped**.                       | *start\_done* → **idle**<br>*start\_failed* → **stopped**                            |
| **idle**        | Broker healthy, no messages written to it or read from it recently.                           | *start\_done* or *no\_data\_timeout* from **active**. | *data\_received* → **active**<br>*degraded* → **degraded**<br>*stop* → **stopping**  |
| **active**      | Broker healthy, messages are written to it or read from it.                                             | *data\_received* from **idle**.                       | *no\_data\_timeout* → **idle**<br>*degraded* → **degraded**<br>*stop* → **stopping** |
| ⚠️ **degraded** | A check in [When Redpanda is degraded](../usage/unified-namespace/redpanda.md#when-redpanda-is-degraded) failed. | *degraded* from **idle/active**.                      | *recovered* → **idle**<br>*stop* → **stopping**                                      |
| *stopping*      | Graceful shutdown (draining clients).                                                 | *stop* from any running state.                        | *stop\_done* → **stopped**                                                           |

---

## 2 — Container Monitor

| State                | Meaning                                    | Enter trigger                                                    | Exit trigger                                       |
| -------------------- | ------------------------------------------ | ---------------------------------------------------------------- | -------------------------------------------------- |
| **active**           | CPU, memory and disk are healthy. [Container: Container thresholds](../usage/instances/container/README.md#container-thresholds) gives the values. | *metrics\_all\_ok* after monitor start **or** from **degraded**. | *metrics\_not\_ok* → **degraded**                  |
| ⚠️ **degraded**      | CPU, memory or disk is degraded. New bridges wait to start. | *metrics\_not\_ok*                                               | *metrics\_all\_ok* → **active**                    |
| monitoring\_stopped  | Watchdog disabled.                         | *stop\_monitoring\_done*                                         | *start\_monitoring* → monitoring\_starting         |
| monitoring\_starting | Monitor service booting.                   | *start\_monitoring*                                              | *start\_monitoring\_done* → **degraded** (initial) |
| monitoring\_stopping | Monitor shutting down.                     | *stop\_monitoring*                                               | *stop\_monitoring\_done* → monitoring\_stopped     |

---

## 3 — Agent Monitor

| State                | Meaning                                      | Enter                    | Exit                                               |
| -------------------- | -------------------------------------------- | ------------------------ | -------------------------------------------------- |
| **active**           | The agent runs and manages the components.         | *metrics\_all\_ok*       | *metrics\_not\_ok* → **degraded**                  |
| ⚠️ **degraded**      | See the reasons in [Agent states](../usage/instances/agent/README.md#agent-states). | *metrics\_not\_ok*       | *metrics\_all\_ok* → **active**                    |
| monitoring\_stopped  | Agent health monitor off.                    | *stop\_monitoring\_done* | *start\_monitoring* → monitoring\_starting         |
| monitoring\_starting | Starting health checks.                      | *start\_monitoring*      | *start\_monitoring\_done* → **degraded** (initial) |
| monitoring\_stopping | Halting checks.                              | *stop\_monitoring*       | *stop\_monitoring\_done* → monitoring\_stopped     |

---

## 4 — Topic Browser Service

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
