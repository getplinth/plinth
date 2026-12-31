# API keys

An API key (a long secret that stands in for a sign-in) lets another system, such as a ticketing tool, request projects
and follow them.

## Make one

As an administrator, open *API keys*, choose **New API key**, give it the name of the system, and copy the key. It is
shown once; Plinth keeps only a hash of it. It works until the date you choose (90 days unless you change it).

## What a key can do

| Can | Cannot |
|---|---|
| list service bundles and quota tiers | approve, reject, withdraw or give up a request |
| check names and submit requests, also for a developer | change any setting, or manage users or keys |
| see and retry **every** request, as a platform engineer can | |

Its requests and audit entries show `API key <name>`.

## Use it

Send the key in the `Authorization` header.

```sh
curl -sS https://plinth.example.com/api/v1/requests \
  -H "Authorization: Bearer $PLINTH_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"service_bundle":"standard","application":"payments","developer_email":"dev@example.com","projects":[{"name":"checkout"}]}'
```

The answer (`202`) has the request's `id`. Read `GET /api/v1/requests/{id}` until `status` is `succeeded`, `failed` or
`rejected`, or let the [webhook](api.md#notifications) tell you.

- **Send `developer_email`.** A key has no e-mail address, so without it nobody is e-mailed the result.
- **Allow at least 30 seconds** for a submit: Plinth checks the names in your systems first.
- **After a timeout, look before sending again** (`GET /api/v1/requests?all=true`). A `409` can mean the first attempt
  worked.
- Submits and retries are limited to 10 a minute for each key, after a burst of 5.

## Keep it safe

- **Revoke** a key that leaked or is no longer used. It stops at once. Requests it already submitted carry on.
- To replace a key, make a new one with a new name, switch the system over, then revoke the old one. Names are not reused.
- A key keeps working if the administrator who made it leaves. Review the list from time to time.
- **Approval:** an administrator who holds a key could submit with it and then approve that request themselves. Give keys
  only to the systems that need them.
