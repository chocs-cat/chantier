# Changelog

## [0.7.0](https://github.com/chocs-cat/chantier/compare/v0.6.0...v0.7.0) (2026-12-30)


### Features

* **plugin:** take a note for chantier from any session ([#76](https://github.com/chocs-cat/chantier/issues/76)) ([68dbeb9](https://github.com/chocs-cat/chantier/commit/68dbeb942aa0defbba975a05955d64819a683d67)), refs [#40](https://github.com/chocs-cat/chantier/issues/40)
* **tui:** list, open and delete notes ([#72](https://github.com/chocs-cat/chantier/issues/72)) ([36487cc](https://github.com/chocs-cat/chantier/commit/36487cc2f2119ea87ada83058e66bf8edb3c60db)), refs [#69](https://github.com/chocs-cat/chantier/issues/69)
* **tui:** offer the agent plugin and keep it current ([#83](https://github.com/chocs-cat/chantier/issues/83)) ([2d1f2a9](https://github.com/chocs-cat/chantier/commit/2d1f2a91070703a5497210e2d364087940018d80)), refs [#40](https://github.com/chocs-cat/chantier/issues/40) [#78](https://github.com/chocs-cat/chantier/issues/78) [#79](https://github.com/chocs-cat/chantier/issues/79)
* **tui:** start a session from a note ([#74](https://github.com/chocs-cat/chantier/issues/74)) ([7445aec](https://github.com/chocs-cat/chantier/commit/7445aecc5e14da7c7061c53a2456ca34b84d07cf)), refs [#51](https://github.com/chocs-cat/chantier/issues/51)

## [0.6.0](https://github.com/chocs-cat/chantier/compare/v0.5.0...v0.6.0) (2026-12-29)


### Features

* **notes:** add notes from any directory ([#68](https://github.com/chocs-cat/chantier/issues/68)) ([b47e930](https://github.com/chocs-cat/chantier/commit/b47e9307c0a1a9754633028097ab328f408930e7))

## [0.5.0](https://github.com/chocs-cat/chantier/compare/v0.4.0...v0.5.0) (2026-12-25)


### Features

* **tui:** create and delete skills ([#63](https://github.com/chocs-cat/chantier/issues/63)) ([6b2dbb5](https://github.com/chocs-cat/chantier/commit/6b2dbb57dd632fe76ad729fd29759e80d920450c)), refs [#39](https://github.com/chocs-cat/chantier/issues/39)
* **tui:** list skills and open files from a TUI ([#59](https://github.com/chocs-cat/chantier/issues/59)) ([e415794](https://github.com/chocs-cat/chantier/commit/e41579418f6785387eb4f1360fc1be316ab60443))

## [0.4.0](https://github.com/chocs-cat/chantier/compare/v0.3.0...v0.4.0) (2026-12-23)


### Features

* **sessions:** list the directory's sessions ([#45](https://github.com/chocs-cat/chantier/issues/45)) ([e1d17ef](https://github.com/chocs-cat/chantier/commit/e1d17efe4e66004328c0a280ea750f00a0812c1e))
* **sessions:** resume a session by its id ([#48](https://github.com/chocs-cat/chantier/issues/48)) ([3ca5ce0](https://github.com/chocs-cat/chantier/commit/3ca5ce09da97c0a33348107cdd2da72136bc46ec)), refs [#38](https://github.com/chocs-cat/chantier/issues/38)

## [0.3.0](https://github.com/chocs-cat/chantier/compare/v0.2.1...v0.3.0) (2026-12-21)


### Features

* **doctor:** say what is wrong in the chantier directory ([#28](https://github.com/chocs-cat/chantier/issues/28)) ([cc9c08d](https://github.com/chocs-cat/chantier/commit/cc9c08d190f4aaa1faca3c0d33bbd93aca03e05c))
* **init:** create the chantier directory with chantier init ([#26](https://github.com/chocs-cat/chantier/issues/26)) ([0cd0b5b](https://github.com/chocs-cat/chantier/commit/0cd0b5bdc94e0bebfed229e867d191681732f71d))
* **mcp:** read chantier.toml and launch its MCP servers ([#19](https://github.com/chocs-cat/chantier/issues/19)) ([9cda5a3](https://github.com/chocs-cat/chantier/commit/9cda5a3940516f41a5c45ce2bf307742109a7893))
* **render:** render each harness's files from chantier.toml ([#21](https://github.com/chocs-cat/chantier/issues/21)) ([928ea26](https://github.com/chocs-cat/chantier/commit/928ea26cc0426e922ee3447631f84c47d9b416f0))
* **sessions:** record sessions from a harness's session hook ([#15](https://github.com/chocs-cat/chantier/issues/15)) ([3137960](https://github.com/chocs-cat/chantier/commit/31379602c95f0dfbb20e2a0175720e6e26cfbcd3))

## [0.2.1](https://github.com/chocs-cat/chantier/compare/v0.2.0...v0.2.1) (2026-12-20)


### Bug Fixes

* build release binaries again (valid GoReleaser ldflags) ([#10](https://github.com/chocs-cat/chantier/issues/10)) ([70c8998](https://github.com/chocs-cat/chantier/commit/70c899871f2af986db0feb09a7dd587d608f5830))

## [0.2.0](https://github.com/chocs-cat/chantier/compare/v0.1.0...v0.2.0) (2026-12-20)


### Features

* add a --version flag ([#7](https://github.com/chocs-cat/chantier/issues/7)) ([b3eeef4](https://github.com/chocs-cat/chantier/commit/b3eeef469f305be90926e382e62ed625e8da8e65)), refs [#6](https://github.com/chocs-cat/chantier/issues/6)

## 0.1.0 (2026-12-20)


### Features

* honor CHANTIER_HOME and --dir when locating the chantier directory ([#3](https://github.com/chocs-cat/chantier/issues/3)) ([1c9964f](https://github.com/chocs-cat/chantier/commit/1c9964f1402da9f2b69e83bfeb1a20a9aa0c4e66)), refs [#2](https://github.com/chocs-cat/chantier/issues/2)
