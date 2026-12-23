# Topic Browser GraphQL API

{% hint style="info" %}
**Early Access.** The GraphQL API lets developers query the Unified Namespace programmatically. It's experimental and off by default. To turn it on, set `agent.graphql.enabled: true` in the `agent:` block of your `umh-core` instance configuration. See [Configuration](#configuration) for all options.
{% endhint %}

## Overview
Query the topics of the Unified Namespace, with their metadata and latest message.

- **Endpoint:** `http://localhost:8090/graphql`
- **Default:** Disabled; opt in with `agent.graphql.enabled: true`
- **Authentication:** None (open by default)

## Schema

### Queries
```graphql
type Query {
  topics(filter: TopicFilter, limit: Int = 100): [Topic!]!
  topic(topic: String!): Topic
}
```

`topics` returns at most 100 topics unless you set `limit`.

### Types
```graphql
type Topic {
  topic: String!
  metadata: [MetadataKV!]!
  lastEvent: Event    # Latest event only
}

type MetadataKV {
  key: String!
  value: String!
}

interface Event {
  producedAt: Time!
  headers: [MetadataKV!]!
}

type TimeSeriesEvent implements Event {
  producedAt: Time!
  headers: [MetadataKV!]!
  sourceTs: Time!
  scalarType: ScalarType!    # NUMERIC, STRING or BOOLEAN
  numericValue: Float
  stringValue: String
  booleanValue: Boolean
}

type RelationalEvent implements Event {
  producedAt: Time!
  headers: [MetadataKV!]!
  json: JSON!
}

input TopicFilter {
  text: String    # Searches in the topic and the metadata
  meta: [MetaExpr!]
}

input MetaExpr {
  key: String!
  eq: String
}
```

## Example Queries

### First 1,000 topics:
```graphql
{ topics(limit: 1000) { topic metadata { key value } } }
```

### Filter by text:
```graphql
{ topics(filter: { text: "temperature" }) { topic } }
```

### Filter by metadata:
```graphql
{
  topics(filter: { 
    meta: [{ key: "data_contract", eq: "_pump" }] 
  }) {
    topic
    lastEvent {
      ... on TimeSeriesEvent {
        producedAt
        numericValue
      }
    }
  }
}
```

### Single topic:
```graphql
{
  topic(topic: "umh.v1.acme.plant1.line4.sensor1._raw.temperature") {
    metadata { key value }
    lastEvent {
      ... on TimeSeriesEvent {
        producedAt
        numericValue
        scalarType
      }
    }
  }
}
```

## Using curl

### Basic query:
```bash
curl -X POST http://localhost:8090/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ topics(limit: 3) { topic } }"}'
```

### Filter query:
```bash
curl -X POST http://localhost:8090/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ topics(filter: { text: \"pump\" }) { topic lastEvent { ... on TimeSeriesEvent { numericValue } } } }"}'
```

## Limitations
- **History:** Latest event only (no historical data)
- **Subscriptions:** Not supported (queries only)
- **Rate Limiting:** None (use responsibly)
- **Scope:** Single UMH instance only

## Configuration
```yaml
agent:
  graphql:
    enabled: false   # Default: false; set true to opt in
    port: 8090      # Default: 8090
    debug: false    # Set true for GraphiQL UI
    corsOrigins: [] # Default: allows all origins
```

## Security

The API has no authentication. Anyone who can reach port 8090 can read every topic, so do not publish the port beyond the machines that need it. `corsOrigins` limits which websites can call the API from a browser.
