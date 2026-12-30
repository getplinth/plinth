# Azure Container Registry driver

Driver `acr` implements `provider.Registry` for Azure Container Registry (ACR). Plinth can run anywhere: it only needs to
reach `login.microsoftonline.com` and `management.azure.com`. Only the public Azure cloud is supported.

It has been tested against a pretend Azure only. Run the test below on your own registry before real use.

## What a project gets

- A **scope map** (Azure's list of what a token may do) allowing pull and push on `<tenant>-<project>` and on everything
  under `<tenant>-<project>/`.
- A **token** (a user name and password) bound to that scope map. Plinth delivers it to the git host and the clusters and
  does not store it.

ACR creates the repository itself on the first push.

## Set up in Azure

1. Create an app registration and a client secret for it. Note the tenant ID, the application (client) ID and the secret.
2. Create a custom role with these actions, and assign it to that app **on the registry only**:

   ```
   Microsoft.ContainerRegistry/registries/read
   Microsoft.ContainerRegistry/registries/operationStatuses/read
   Microsoft.ContainerRegistry/registries/scopeMaps/read
   Microsoft.ContainerRegistry/registries/scopeMaps/write
   Microsoft.ContainerRegistry/registries/scopeMaps/delete
   Microsoft.ContainerRegistry/registries/tokens/read
   Microsoft.ContainerRegistry/registries/tokens/write
   Microsoft.ContainerRegistry/registries/tokens/delete
   Microsoft.ContainerRegistry/registries/tokens/operationStatuses/read
   Microsoft.ContainerRegistry/registries/scopeMaps/operationStatuses/read
   Microsoft.ContainerRegistry/registries/generateCredentials/action
   ```

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `tenant_id` | yes | Microsoft Entra tenant ID |
| `client_id` | yes | Application (client) ID of the app registration |
| `client_secret` | yes | Its secret |
| `subscription_id` | yes | Subscription holding the registry |
| `resource_group` | yes | Resource group of the registry |
| `registry_name` | yes | Name without `.azurecr.io` |
| `adopt_existing` | no | `true` takes over scope maps and tokens Plinth did not create |

## Behaviour and limits

- Azure allows 50 letters, digits and hyphens in scope map and token names. Other names are shortened and get a short code.
- A scope map is Plinth's when its description is "Managed by Plinth". Others are refused unless `adopt_existing` is set.
- Deleting removes the token and the scope map. **Images stay** in the registry.
- Token passwords do not expire. A new password can take about a minute to work.
- The app secret does expire. Plinth does not renew it.
- One token per project: about 100 projects on the Basic tier, 500 on Standard and 50,000 on Premium.

## Test on a real registry

Set `PLINTH_TEST_ACR_TENANT_ID`, `_CLIENT_ID`, `_CLIENT_SECRET`, `_SUBSCRIPTION_ID`, `_RESOURCE_GROUP` and `_REGISTRY`, then run
`make itest-acr`. It creates a scope map and a token, checks they can push to their own repositories and no others, and removes them.
