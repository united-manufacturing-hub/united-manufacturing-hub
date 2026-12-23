# Set Up with Docker

The command below connects the instance to the Management Console. To run umh-core without it, leave out `AUTH_TOKEN` and `API_URL` and configure the instance in `config.yaml`.

Find the latest version on the [Releases](https://github.com/united-manufacturing-hub/united-manufacturing-hub/releases) page and replace `<VERSION>` with your selected version.

```bash
docker volume create umh-core-data

docker run -d \
  --name umh-core \
  --restart unless-stopped \
  --env AUTH_TOKEN=your-token \
  --env LOCATION_0=your-location \
  --env RELEASE_CHANNEL=stable \
  --env API_URL=https://management.umh.app/api \
  --volume umh-core-data:/data \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

Behind a corporate firewall or proxy, see [Network and Connections](../../security/umh-core/network-configuration.md) for the hosts to allowlist, the proxy settings and your corporate CA.
