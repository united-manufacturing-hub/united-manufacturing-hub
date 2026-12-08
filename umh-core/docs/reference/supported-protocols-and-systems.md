# Supported Protocols and Systems

<!-- Generated from the Management Console template files after each release. Change a template there: the next release overwrites edits made here. -->

This page lists the templates in the Management Console and the protocol each one uses. Generic templates for Benthos inputs that only move data inside umh-core, such as Broker or Stdin, are left out. A template fills in a bridge for one external system, or a stand-alone flow, and you adapt it to your setup.

To use a bridge template, click **Add Bridge**, then **Create From Scratch**, and pick the template from the list. A stand-alone template is in the **Select a sample** list of a stand-alone flow.

- **Type**: a Bridge template sets up a [bridge](../usage/data-flows/bridges.md). A Stand-alone template sets up a [stand-alone flow](../usage/data-flows/stand-alone-flow.md).
- **Read Flow** and **Write Flow**: Yes or No says whether the template includes that flow. You can add a missing flow yourself when the reference of the protocol lists the input or output it needs. Stand-alone templates show N/A, because they have no read or write flow.
- **Protocol**: the inputs and outputs the template uses, linked to their benthos-umh or Redpanda Connect reference. N/A means the template names none.
- When a row names several, "read" marks the input of the read flow and "write" the output of the write flow. For a stand-alone template, "input" and "output" mark the two ends of the flow.
- A note at the end of a description says when a template is early access, and which switches to turn on under **Settings** > **Early access features**. Another note says when a template needs a newer umh-core version.

| Template Name | Description | Type | Protocol | Read Flow | Write Flow |
| --- | --- | --- | --- | --- | --- |
| ADS | Experimental: Beckhoff ADS protocol for TwinCAT 2 and TwinCAT 3 PLCs. Tested on CX7000 and CX8190 (TwinCAT 3) and CX1020 (TwinCAT 2). Needs a umh-core version with benthos-umh 0.16.0 or later. | Bridge | [Beckhoff ADS](https://docs.umh.app/benthos-umh/input/beckhoff-ads) | Yes | No |
| AMQP.0.9 | Benthos `amqp_0_9` input. | Bridge | [`amqp_0_9`](https://docs.redpanda.com/redpanda-connect/components/inputs/amqp_0_9/) | Yes | No |
| AMQP.1 | Benthos `amqp_1` input. | Bridge | [`amqp_1`](https://docs.redpanda.com/redpanda-connect/components/inputs/amqp_1/) | Yes | No |
| AWS Kinesis | Benthos `aws_kinesis` input. | Bridge | [`aws_kinesis`](https://docs.redpanda.com/redpanda-connect/components/inputs/aws_kinesis/) | Yes | No |
| AWS S3 | Benthos `aws_s3` input. | Bridge | [`aws_s3`](https://docs.redpanda.com/redpanda-connect/components/inputs/aws_s3/) | Yes | No |
| AWS Sqs | Benthos `aws_sqs` input. | Bridge | [`aws_sqs`](https://docs.redpanda.com/redpanda-connect/components/inputs/aws_sqs/) | Yes | No |
| Azure Blob Storage | Benthos `azure_blob_storage` input. | Bridge | [`azure_blob_storage`](https://docs.redpanda.com/redpanda-connect/components/inputs/azure_blob_storage/) | Yes | No |
| Azure Cosmosdb | Benthos `azure_cosmosdb` input. | Bridge | [`azure_cosmosdb`](https://docs.redpanda.com/redpanda-connect/components/inputs/azure_cosmosdb/) | Yes | No |
| Azure Queue Storage | Benthos `azure_queue_storage` input. | Bridge | [`azure_queue_storage`](https://docs.redpanda.com/redpanda-connect/components/inputs/azure_queue_storage/) | Yes | No |
| Azure Table Storage | Benthos `azure_table_storage` input. | Bridge | [`azure_table_storage`](https://docs.redpanda.com/redpanda-connect/components/inputs/azure_table_storage/) | Yes | No |
| babtec\_txt\_export | Writes the active production orders as a semicolon-separated TXT file into the import folder of Babtec (CAQ) every 120 seconds, one line per order: order;status;product;good quantity;plant. Reads the orders with SQL from your database. Replace the CHANGE\_ME DSN and query in the pipeline, and mount the Babtec import share into the umh-core container at /data/babtec. | Stand-alone | [`generate`](https://docs.redpanda.com/redpanda-connect/components/inputs/generate/) (input), [`file`](https://docs.redpanda.com/redpanda-connect/components/outputs/file/) (output) | N/A | N/A |
| Beanstalkd | Benthos `beanstalkd` input. | Bridge | [`beanstalkd`](https://docs.redpanda.com/redpanda-connect/components/inputs/beanstalkd/) | Yes | No |
| Cassandra | Benthos `cassandra` input. | Bridge | [`cassandra`](https://docs.redpanda.com/redpanda-connect/components/inputs/cassandra/) | Yes | No |
| Cockroachdb Changefeed | Benthos `cockroachdb_changefeed` input. | Bridge | [`cockroachdb_changefeed`](https://docs.redpanda.com/redpanda-connect/components/inputs/cockroachdb_changefeed/) | Yes | No |
| CSV | Benthos `csv` input. | Bridge | [`csv`](https://docs.redpanda.com/redpanda-connect/components/inputs/csv/) | Yes | No |
| Discord | Benthos `discord` input. | Bridge | [`discord`](https://docs.redpanda.com/redpanda-connect/components/inputs/discord/) | Yes | No |
| Ethernet/IP | Ethernet/IP (CIP) client for Rockwell, Beckhoff and Wago controllers. | Bridge | [Ethernet/IP](https://docs.umh.app/benthos-umh/input/ethernet-ip) | Yes | No |
| Example Pump | Pump bridge that generates random temperature, pressure and vibration data into the \_pump\_v1 contract, without having to connect to hardware. Create the pump data model and the \_pump\_v1 contract first, as shown under Example: Pump in the Data Modeling Guide. | Bridge | [`generate`](https://docs.redpanda.com/redpanda-connect/components/inputs/generate/) | Yes | No |
| File | Benthos `file` input. | Bridge | [`file`](https://docs.redpanda.com/redpanda-connect/components/inputs/file/) | Yes | No |
| GCP Bigquery Select | Benthos `gcp_bigquery_select` input. | Bridge | [`gcp_bigquery_select`](https://docs.redpanda.com/redpanda-connect/components/inputs/gcp_bigquery_select/) | Yes | No |
| GCP Cloud Storage | Benthos `gcp_cloud_storage` input. | Bridge | [`gcp_cloud_storage`](https://docs.redpanda.com/redpanda-connect/components/inputs/gcp_cloud_storage/) | Yes | No |
| GCP Pubsub | Benthos `gcp_pubsub` input. | Bridge | [`gcp_pubsub`](https://docs.redpanda.com/redpanda-connect/components/inputs/gcp_pubsub/) | Yes | No |
| generate\_to\_stdout | Generate a fixed message every second and print it to stdout. | Stand-alone | [`generate`](https://docs.redpanda.com/redpanda-connect/components/inputs/generate/) (input), [`stdout`](https://docs.redpanda.com/redpanda-connect/components/outputs/stdout/) (output) | N/A | N/A |
| Hdfs | Benthos `hdfs` input. | Bridge | [`hdfs`](https://docs.redpanda.com/redpanda-connect/components/inputs/hdfs/) | Yes | No |
| Historian (auto-connect) | Save data from the UNS into the instance's configured Historian (TimescaleDB); no connection details needed. | Bridge | [TimescaleDB Historian](https://docs.umh.app/benthos-umh/output/historian) | No | Yes |
| HTTP Client | HTTP client for reading and writing. | Bridge | [`http_client`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_client/) (read), [`http_client`](https://docs.redpanda.com/redpanda-connect/components/outputs/http_client/) (write) | Yes | Yes |
| HTTP Server | Benthos `http_server` input. | Bridge | [`http_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_server/) | Yes | No |
| http\_to\_uns\_classify\_downtimes | HTTP write-back endpoint: validates browser/Grafana POSTs (envelope + per-contract payload) and publishes machine-state / downtime commands to the UNS. 400s are returned to the caller via sync\_response. | Stand-alone | [`http_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_server/) (input), [`switch`](https://docs.redpanda.com/redpanda-connect/components/outputs/switch/) (output) | N/A | N/A |
| InfluxDB 2 Historian | Archive a UNS data contract into InfluxDB 2 as line protocol over HTTP. | Bridge | [`http_client`](https://docs.redpanda.com/redpanda-connect/components/outputs/http_client/) | No | Yes |
| Janitza Energy Meter | Voltage, current, power, frequency and energy from Janitza UMG energy meters. | Bridge | [Modbus](https://docs.umh.app/benthos-umh/input/modbus) | Yes | No |
| Kafka | Benthos `kafka` input. | Bridge | [`kafka`](https://docs.redpanda.com/redpanda-connect/components/inputs/kafka/) | Yes | No |
| Kafka Franz | Benthos `kafka_franz` input. | Bridge | [`kafka_franz`](https://docs.redpanda.com/redpanda-connect/components/inputs/kafka_franz/) | Yes | No |
| khs\_tcp\_mdi\_lm | Poll a KHS machine over TCP (MDI-LM protocol) — send a watchdog request, parse the \~1416-byte binary response into PackML/OEE tags and publish to the UNS. Requires a "\_ws\_standard\_v1" data contract on the instance (structure: status.cur\_mode/cur\_prog/cur\_state/error\_code, speed.\*, product.\*, count.\*). | Stand-alone | [`generate`](https://docs.redpanda.com/redpanda-connect/components/inputs/generate/) (input), [UNS](https://docs.umh.app/benthos-umh/output/uns-output) (output) | N/A | N/A |
| Last Indicator Value | Write last indicator values to an SAP Digital Manufacturing Endpoint. | Bridge | [`http_client`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_client/) (read), [`http_client`](https://docs.redpanda.com/redpanda-connect/components/outputs/http_client/) (write) | Yes | Yes |
| Machine State Write Bridge | Consumes \_downtime / \_downtime\_definition commands from the UNS and applies them to the machine-state catalogue in TimescaleDB (classify/reclassify, state add/edit, KPI categories, OEE-class + per-state colours, translations). Self-bootstraps the umh catalogue on first connect. | Bridge | [`sql_raw`](https://docs.redpanda.com/redpanda-connect/components/outputs/sql_raw/) | No | Yes |
| Modbus TCP | Modbus TCP client for PLCs, drives, meters and gateways. | Bridge | [Modbus](https://docs.umh.app/benthos-umh/input/modbus) | Yes | No |
| Mongodb | Benthos `mongodb` input. | Bridge | [`mongodb`](https://docs.redpanda.com/redpanda-connect/components/inputs/mongodb/) | Yes | No |
| MQTT | MQTT broker client for IoT sensors, gateways and edge devices. | Bridge | [`mqtt`](https://docs.redpanda.com/redpanda-connect/components/inputs/mqtt/) | Yes | No |
| Nanomsg | Benthos `nanomsg` input. | Bridge | [`nanomsg`](https://docs.redpanda.com/redpanda-connect/components/inputs/nanomsg/) | Yes | No |
| Nats | Benthos `nats` input. | Bridge | [`nats`](https://docs.redpanda.com/redpanda-connect/components/inputs/nats/) | Yes | No |
| Nats Jetstream | Benthos `nats_jetstream` input. | Bridge | [`nats_jetstream`](https://docs.redpanda.com/redpanda-connect/components/inputs/nats_jetstream/) | Yes | No |
| Nats Kv | Benthos `nats_kv` input. | Bridge | [`nats_kv`](https://docs.redpanda.com/redpanda-connect/components/inputs/nats_kv/) | Yes | No |
| Nats Stream | Benthos `nats_stream` input. | Bridge | [`nats_stream`](https://docs.redpanda.com/redpanda-connect/components/inputs/nats_stream/) | Yes | No |
| Nsq | Benthos `nsq` input. | Bridge | [`nsq`](https://docs.redpanda.com/redpanda-connect/components/inputs/nsq/) | Yes | No |
| OPC-UA | OPC UA client for industrial automation servers and gateways. | Bridge | [OPC UA](https://docs.umh.app/benthos-umh/input/opc-ua-input) | Yes | No |
| Parquet | Benthos `parquet` input. | Bridge | [`parquet`](https://docs.redpanda.com/redpanda-connect/components/inputs/parquet/) | Yes | No |
| Pulsar | Benthos `pulsar` input. | Bridge | [`pulsar`](https://docs.redpanda.com/redpanda-connect/components/inputs/pulsar/) | Yes | No |
| Quantity Confirmation | Write quantity confirmation to an SAP Digital Manufacturing Endpoint. | Bridge | [`http_client`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_client/) (read), [`http_client`](https://docs.redpanda.com/redpanda-connect/components/outputs/http_client/) (write) | Yes | Yes |
| Redis List | Benthos `redis_list` input. | Bridge | [`redis_list`](https://docs.redpanda.com/redpanda-connect/components/inputs/redis_list/) | Yes | No |
| Redis Pubsub | Benthos `redis_pubsub` input. | Bridge | [`redis_pubsub`](https://docs.redpanda.com/redpanda-connect/components/inputs/redis_pubsub/) | Yes | No |
| Redis Scan | Benthos `redis_scan` input. | Bridge | [`redis_scan`](https://docs.redpanda.com/redpanda-connect/components/inputs/redis_scan/) | Yes | No |
| Redis Streams | Benthos `redis_streams` input. | Bridge | [`redis_streams`](https://docs.redpanda.com/redpanda-connect/components/inputs/redis_streams/) | Yes | No |
| s7comm | Siemens S7Comm protocol for S7-300/400/1200/1500 PLCs. | Bridge | [Siemens S7](https://docs.umh.app/benthos-umh/input/siemens-s7) | Yes | No |
| sap\_loipro05\_http\_to\_uns | Built for LOIPRO05, the SAP production order IDoc: receives the orders as XML over HTTP (from ECC or S/4HANA) and publishes each IDoc to the UNS as JSON under \_raw.production\_order, one message per order. Answers SAP with HTTP 200, or 400 when the body is not XML. A check that answers every non-LOIPRO request with 400 is prepared in the script. Route your nginx ingress to port 8041 of umh-core and replace the CHANGE\_ME location in the pipeline. | Stand-alone | [`http_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_server/) (input), [`switch`](https://docs.redpanda.com/redpanda-connect/components/outputs/switch/) (output) | N/A | N/A |
| sap\_me\_http\_sync\_response | Synchronous HTTP to SOAP gateway for SAP ME, for machines that call SAP PCo-style REST methods (GET /Methods/&lt;method&gt;?params) and block until SAP ME answers. Each call becomes a SOAP request to SAP ME, the reply goes back to the machine as XML in the same HTTP response, and accepted calls are also published to the UNS. Set SAP\_ME\_URL, SAP\_ME\_USER and SAP\_ME\_PASSWORD on the instance, then replace every CHANGE\_ME in the pipeline and output. | Stand-alone | [`http_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_server/) (input), [`broker`](https://docs.redpanda.com/redpanda-connect/components/outputs/broker/) (output) | N/A | N/A |
| Sensorconnect | IO-Link sensor integration with automatic IODD processing. | Bridge | [IO-Link (sensorconnect)](https://docs.umh.app/benthos-umh/input/ifm-io-link-master-sensorconnect) | Yes | No |
| SFTP | Benthos `sftp` input. | Bridge | [`sftp`](https://docs.redpanda.com/redpanda-connect/components/inputs/sftp/) | Yes | No |
| SFTP File | Reads text files (CSV, TXT, JSON) from an SFTP server and publishes each file's content as one tag, named after the file. New files are picked up every 10 seconds. | Bridge | [`sftp`](https://docs.redpanda.com/redpanda-connect/components/inputs/sftp/) | Yes | No |
| Snowflake PUT | Upload batched messages as files to a Snowflake internal stage via the snowflake\_put output. | Bridge | `snowflake_put` | No | Yes |
| Socket | Benthos `socket` input. | Bridge | [`socket`](https://docs.redpanda.com/redpanda-connect/components/inputs/socket/) | Yes | No |
| Socket Server | Benthos `socket_server` input. | Bridge | [`socket_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/socket_server/) | Yes | No |
| Splunk | Benthos `splunk` input. | Bridge | `splunk` | Yes | No |
| SQL Raw | Benthos `sql_raw` input. | Bridge | [`sql_raw`](https://docs.redpanda.com/redpanda-connect/components/inputs/sql_raw/) | Yes | No |
| SQL Select | Benthos `sql_select` input. | Bridge | [`sql_select`](https://docs.redpanda.com/redpanda-connect/components/inputs/sql_select/) | Yes | No |
| stream\_fsm\_ws\_standard\_to\_machine\_state | Fold Weihenstephan PackML/OEE status (cur\_state, cur\_prog, cur\_mode) into a single WS Pack 9 machine-state code and republish to the UNS. Consumes "\_ws\_standard\_v1" (status.\*) and produces "\_machine\_state\_v1" (tag "state"); both contracts must exist on the instance. | Stand-alone | [UNS](https://docs.umh.app/benthos-umh/input/uns-input) (input), [UNS](https://docs.umh.app/benthos-umh/output/uns-output) (output) | N/A | N/A |
| Subprocess | Benthos `subprocess` input. | Bridge | [`subprocess`](https://docs.redpanda.com/redpanda-connect/components/inputs/subprocess/) | Yes | No |
| Twitter Search | Benthos `twitter_search` input. | Bridge | [`twitter_search`](https://docs.redpanda.com/redpanda-connect/components/inputs/twitter_search/) | Yes | No |
| uns\_instance\_bridge\_receiver | Receive a compressed UNS stream from another instance over HTTP and publish it to the local UNS (downstream end of an instance bridge). | Stand-alone | [`http_server`](https://docs.redpanda.com/redpanda-connect/components/inputs/http_server/) (input), [UNS](https://docs.umh.app/benthos-umh/output/uns-output) (output) | N/A | N/A |
| uns\_instance\_bridge\_sender | Read the local UNS, compress and forward it to another instance over HTTP (upstream end of an instance bridge). | Stand-alone | [`kafka`](https://docs.redpanda.com/redpanda-connect/components/inputs/kafka/) (input), [`http_client`](https://docs.redpanda.com/redpanda-connect/components/outputs/http_client/) (output) | N/A | N/A |
| Virtual PLC | Siemens S7comm bridge preconfigured for a S7comm test simulator. Reads DB1.I0 (mode), DB1.R4 (temperature), DB1.DI8 (rpm) and DB1.X12.0 (error) into the historian. Run the simulator from the Docker image skumh/s7comm-simulator:0.1 (S7comm on port 102). Source: https://github.com/krgrsebastian/S7Comm-Simulator. | Bridge | [Siemens S7](https://docs.umh.app/benthos-umh/input/siemens-s7) | Yes | No |
| Websocket | Benthos `websocket` input. | Bridge | [`websocket`](https://docs.redpanda.com/redpanda-connect/components/inputs/websocket/) | Yes | No |
| Zmq4 | Benthos `zmq4` input. | Bridge | `zmq4` | Yes | No |

Generated from the template files of Management Console release 2026-12-04.
