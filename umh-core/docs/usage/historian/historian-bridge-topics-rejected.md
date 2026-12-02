# Historian Bridge Topics Rejected

After an upgrade to umh-core 0.45.0, a Historian bridge shows as degraded, or its deploy fails with
"the write flow topics need changes".

## Cause

Historian bridges created with an older Management Console subscribe to every topic in the Unified
Namespace, or to every topic at and below their bridge location, and keep only their own data
contract. From 0.45.0, a write flow may subscribe to only one data contract at the bridge location
and below, as described in [Topic validation](../data-flows/write-flow.md#topic-validation), so
umh-core does not start these bridges.

## What to do

1. Open the bridge, select **Edit Config** and the **Write Flow** tab.
2. In **UMH Topics**, switch to **Code**. The **Visual** mode cannot show the old topic.
   Replace the topic pattern with one that starts at the bridge location and names the data contract and
   its versions. For a bridge at `enterprise.site` that stores `pump` versions 1 and 2:
   `^umh\.v1\.enterprise\.site\.(?:[^._][^.]*\.)*_pump_v(?:1|2)\.`
3. Click **Save & Deploy**.

If the message names another problem, see
[Write Flow Topics Rejected](../data-flows/write-flow-topics-rejected.md#write-flow-rejection-messages-explained),
which explains each message.
