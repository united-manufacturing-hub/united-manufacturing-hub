# Support Status of Features

UMH Core has one intended way to do each job: its product feature. This page says what we promise for a product feature, and for the other ways people use UMH Core, so that you know what you can build on. The protocols and systems UMH Core connects to are listed in [Supported Protocols and Systems](reference/supported-protocols-and-systems.md).

A page that names a component or a part of one says whether it is a product feature, an early access feature or a supported path, so you do not have to come back here to find out. A guide or a troubleshooting page below it has the same status as the component it belongs to and does not repeat it. Early access features are the exception: every page of one says so, guides and troubleshooting pages included.

## Product features

A product feature is the one way UMH Core intends for a job. It has its place in the Management Console, we keep building on it, and you can [ask us](get-help.md) to change it.

Most of this documentation describes product features.

## Early access features

An early access feature is a product feature we are still finishing. It can change or break without notice, and we do not fully support it yet. Each page of one says so, and says how to switch it on: in the [Management Console](management-console/README.md) under **Settings**, **Early Access Features**, or for UMH Core with a field in the config file or an environment variable.

An early access feature will become the intended way to do its job. A supported path will not, however long we keep it working. Weigh that when you decide what to build on.

## Supported paths

A supported path is a way to do a job that no product feature covers, or a way we keep after a product feature has taken over its job. We have committed to keeping it. For example, a write flow subscribes to data that is not time-series through the `_raw` data contract.

We keep a supported path working, and we fix faults in it. We do not extend it: it gets no new options, and the Management Console shows it only when **Advanced mode** is on under **Settings**.

If a supported path is not enough for what you need, [tell us](get-help.md) what you are trying to do. We can act on that as a request for the product feature that would do the job. When such a feature ships, the supported path keeps working, and you decide whether and when to move to the feature.

## Provisional paths

A provisional path is a way to use UMH Core that works today and that we have not committed to keep. It may change, and you may have to move your setup to something else. For example, linking two UMH Core instances with Kafka bridges is a provisional path. The supported path is an instance bridge built from the templates in the Management Console, as [Unified Namespace Across Several Sites](production/architecture-patterns/unified-namespace-across-several-sites.md) shows.

The documentation describes a provisional path only where no product feature or supported path does the job yet. The page that describes it calls it a provisional path. If you rely on one, [tell us](get-help.md), so that we know who to warn.

## Forced actions

A forced action is an action that an authenticated user carries out although the system's check on that action has failed. The check keeps running after a forced action, and the system keeps reporting that the state is wrong. A compatibility flag instead changes what the system considers correct, so the check no longer fails. For example, **Save Anyway** in the Management Console saves a bridge that did not become healthy in time.

A blocked action can cost more than the wrong state the check found: in a running plant, data that is not collected is lost for good.

## Emergency settings

Some checks have an emergency setting that turns the check off, so data keeps flowing while you fix what the check found. Whatever the setting guards shows as degraded while it is in place, so it is not left on by accident. The page that documents the check documents its emergency setting, as [Bridges Do Not Start](usage/data-flows/bridges-do-not-start.md) does for bridge admission.
