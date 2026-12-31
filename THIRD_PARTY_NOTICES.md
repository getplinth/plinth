# Third-party notices

Plinth is licensed under the Apache License 2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)). It includes and
depends on the software below. The security workflow rejects a pull request that adds a copyleft (GPL, AGPL, LGPL)
dependency.

## Bundled in the web interface (and so in the binary and the container image)

| Component | Licence | Copyright |
|---|---|---|
| [React](https://react.dev) and React DOM 19 | MIT | Copyright (c) Facebook, Inc. and its affiliates |
| [React Router](https://reactrouter.com) 7 | MIT | Copyright (c) React Training LLC 2015-2019, Remix Software Inc. 2020-2021 |
| [oidc-client-ts](https://github.com/authts/oidc-client-ts) | Apache-2.0 | Copyright authors of oidc-client-ts |
| [shadcn/ui](https://ui.shadcn.com) components (copied into `web/src/ui`) and [cn](https://github.com/shadcn-ui/cn) | MIT | Copyright (c) 2023 shadcn |
| [Radix UI](https://www.radix-ui.com) primitives | MIT | Copyright (c) 2022 WorkOS |
| [Tailwind CSS](https://tailwindcss.com) (its generated styles) | MIT | Copyright (c) Tailwind Labs, Inc. |
| [class-variance-authority](https://cva.style) | Apache-2.0 | Copyright Joe Bell |
| [Lucide](https://lucide.dev) icons | ISC | Copyright (c) Lucide Contributors, and Cole Bemis (Feather) |
| Geist (font) | SIL OFL 1.1 | Copyright the Geist Project Authors (https://github.com/vercel/geist-font) |

The fonts are shipped unmodified, as web fonts packaged by [Fontsource](https://fontsource.org). The licence texts are in
[third_party/fonts](third_party/fonts). The OFL permits bundling and redistribution, with the notice, and does not
cover the rest of Plinth, which stays under Apache-2.0.

## Linked into the Go binary

Go modules under Apache-2.0 (the Kubernetes client libraries and their dependencies, go-oidc, and others), BSD-3-Clause
(`golang.org/x/...`, the Go standard library's licence, protobuf, uuid), MIT (pgx, testify, ...) and ISC. Each module's
own licence applies; `go list -m all` lists them.

## Build and test tools

Vite, Vitest, TypeScript, Testing Library and their dependencies are used to build and test Plinth and are not part of the
product. One of them (`lightningcss`, used by the build) is MPL-2.0; it is not distributed with Plinth.
