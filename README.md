# mattermost-plugin-dm-allow-external

[![Build Status](https://github.com/jmargulis/mattermost-plugin-dm-allow-external/actions/workflows/ci.yml/badge.svg)](https://github.com/jmargulis/mattermost-plugin-dm-allow-external/actions/workflows/ci.yml)
[![E2E Status](https://github.com/jmargulis/mattermost-plugin-dm-allow-external/actions/workflows/e2e.yml/badge.svg)](https://github.com/jmargulis/mattermost-plugin-dm-allow-external/actions/workflows/e2e.yml)

A Mattermost plugin to allow direct messages based on an external endpoint. External responses are cached based on server response.

## Input to the external endpoint

The external endpoint will receive a POST call along with the following JSON data.
```json
{
    "sender_id": "abc123xyz",
    "recipient_id": "def456uvw"
}
```
## Output from the external endpoint

The external endpoint should respond with the following output. The `cache_seconds` response is optional and will default to 3600 seconds.
1. Allow DM `200 OK`
```json
{
  "allowed": true,
  "cache_seconds": 300
}
```
2. Reject DM `200 OK`
```json
{
  "allowed": false,
  "cache_seconds": 300
}
```
3. Missing or invalid input `400 Bad Request`
```json
{
  "error": "invalid_request",
  "message": "Both sender_id and recipient_id are required.",
  "fields": ["recipient_id"]
}
```
4. Missing or invalid authentication token `401 Unauthorized`
```json
{
  "error": "unauthorized",
  "message": "Invalid or missing authorization token."
}
```
4. Token denied access `403 Forbidden`
```json
{
  "error": "forbidden",
  "message": "The provided token does not have permission to access this resource."
}
```
5. User ID not recognized `404 Not Found`
```json
{
  "error": "user_not_found",
  "message": "No user found matching sender_id 'abc123xyz'.",
  "fields": ["sender_id"]
}
```
6. System failure `500 Internal Server Error`
```json
{
  "error": "internal_error",
  "message": "An unexpected error occurred. Please try again later."
}
```
7. Downstream error `503 Service Unavailable`
```json
{
  "error": "service_unavailable",
  "message": "Upstream permission service is temporarily unavailable."
}
```

## Test Server

This includes a test server providing different API responses (above) depending on the authentication token provided. To run it use the command:

`go run ./testserver/main.go`

This will run the server at `http://localhost:9200/api/v1/dm-permission`

## Development

To avoid having to manually install your plugin, build and deploy your plugin using one of the following options. In order for the below options to work, you must first enable plugin uploads via your config.json or API and restart Mattermost.

```json
    "PluginSettings" : {
        ...
        "EnableUploads" : true
    }
```

### Development guidance

1. Fewer packages is better: default to the main package unless there's good reason for a new package.

2. Coupling implies same package: don't jump through hoops to break apart code that's naturally coupled.

3. New package for a new interface: a classic example is the sqlstore with layers for monitoring performance, caching and mocking.

4. New package for upstream integration: a discrete client package for interfacing with a 3rd party is often a great place to break out into a new package

### Modifying the server boilerplate

The server code comes with some boilerplate for creating an api, using slash commands, accessing the kvstore and using the cluster package for jobs.

#### Api

api.go implements the ServeHTTP hook which allows the plugin to implement the http.Handler interface. Requests destined for the `/plugins/{id}` path will be routed to the plugin. This file also contains a sample `HelloWorld` endpoint that is tested in plugin_test.go.

#### Command package

This package contains the boilerplate for adding a slash command and an instance of it is created in the `OnActivate` hook in plugin.go. If you don't need it you can delete the package and remove any reference to `commandClient` in plugin.go. The package also contains an example of how to create a mock for testing.

#### KVStore package

This is a central place for you to access the KVStore methods that are available in the `pluginapi.Client`. The package contains an interface for you to define your methods that will wrap the KVStore methods. An instance of the KVStore is created in the `OnActivate` hook.

### Deploying with Local Mode

If your Mattermost server is running locally, you can enable [local mode](https://docs.mattermost.com/administration/mmctl-cli-tool.html#local-mode) to streamline deploying your plugin. Edit your server configuration as follows:

```json
{
    "ServiceSettings": {
        ...
        "EnableLocalMode": true,
        "LocalModeSocketLocation": "/var/tmp/mattermost_local.socket"
    },
}
```

and then deploy your plugin:
```
make deploy
```

You may also customize the Unix socket path:
```bash
export MM_LOCALSOCKETPATH=/var/tmp/alternate_local.socket
make deploy
```

If developing a plugin with a webapp, watch for changes and deploy those automatically:
```bash
export MM_SERVICESETTINGS_SITEURL=http://localhost:8065
export MM_ADMIN_TOKEN=j44acwd8obn78cdcx7koid4jkr
make watch
```

### Deploying with credentials

Alternatively, you can authenticate with the server's API with credentials:
```bash
export MM_SERVICESETTINGS_SITEURL=http://localhost:8065
export MM_ADMIN_USERNAME=admin
export MM_ADMIN_PASSWORD=password
make deploy
```

or with a [personal access token](https://docs.mattermost.com/developer/personal-access-tokens.html):
```bash
export MM_SERVICESETTINGS_SITEURL=http://localhost:8065
export MM_ADMIN_TOKEN=j44acwd8obn78cdcx7koid4jkr
make deploy
```

### Releasing new versions

The version of a plugin is determined at compile time, automatically populating a `version` field in the [plugin manifest](plugin.json):
* If the current commit matches a tag, the version will match after stripping any leading `v`, e.g. `1.3.1`.
* Otherwise, the version will combine the nearest tag with `git rev-parse --short HEAD`, e.g. `1.3.1+d06e53e1`.
* If there is no version tag, an empty version will be combined with the short hash, e.g. `0.0.0+76081421`.

To disable this behaviour, manually populate and maintain the `version` field.

## How to Release

To trigger a release, follow these steps:

1. **For Patch Release:** Run the following command:
    ```
    make patch
    ```
   This will release a patch change.

2. **For Minor Release:** Run the following command:
    ```
    make minor
    ```
   This will release a minor change.

3. **For Major Release:** Run the following command:
    ```
    make major
    ```
   This will release a major change.

4. **For Patch Release Candidate (RC):** Run the following command:
    ```
    make patch-rc
    ```
   This will release a patch release candidate.

5. **For Minor Release Candidate (RC):** Run the following command:
    ```
    make minor-rc
    ```
   This will release a minor release candidate.

6. **For Major Release Candidate (RC):** Run the following command:
    ```
    make major-rc
    ```
   This will release a major release candidate.

## Q&A

### How do I make a server-only or web app-only plugin?

Simply delete the `server` or `webapp` folders and remove the corresponding sections from `plugin.json`. The build scripts will skip the missing portions automatically.

### How do I include assets in the plugin bundle?

Place them into the `assets` directory. To use an asset at runtime, build the path to your asset and open as a regular file:

```go
bundlePath, err := p.API.GetBundlePath()
if err != nil {
    return errors.Wrap(err, "failed to get bundle path")
}

profileImage, err := ioutil.ReadFile(filepath.Join(bundlePath, "assets", "profile_image.png"))
if err != nil {
    return errors.Wrap(err, "failed to read profile image")
}

if appErr := p.API.SetProfileImage(userID, profileImage); appErr != nil {
    return errors.Wrap(err, "failed to set profile image")
}
```

### How do I build the plugin with unminified JavaScript?
Setting the `MM_DEBUG` environment variable will invoke the debug builds. The simplist way to do this is to simply include this variable in your calls to `make` (e.g. `make dist MM_DEBUG=1`).
