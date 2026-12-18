# Architecture Patterns

Architecture patterns describe how to deploy UMH Core for different operational requirements. Each page explains a topology: what components are involved, how they connect, what the pattern guarantees, and when to use it.

These are not step-by-step guides. They describe architectures so you can choose the right one for your site. For deployment procedures, see [Install and Update](../deployment/README.md). For infrastructure-level recovery (container restarts, storage, node rescheduling), see [High Availability](../high-availability.md).

## Patterns

- [Redundant Data Collection](redundant-data-collection.md) -- two umh-core instances reading from redundant PLCs for zero data loss
- [Unified Namespace Across Several Sites](unified-namespace-across-several-sites.md) -- run UMH across several sites by connecting the UMH Core instances of each site to each other
