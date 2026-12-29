# Changelog

## [2.0.5](https://github.com/suree33/gh-pr-todo/compare/v2.0.4...v2.0.5) (2026-12-29)


### Miscellaneous Chores

* **deps:** bump golangci/golangci-lint-action from 9.3.0 to 10.0.0 ([#241](https://github.com/suree33/gh-pr-todo/issues/241)) ([934d19c](https://github.com/suree33/gh-pr-todo/commit/934d19c94a01cfb87312502474a1aa0532c8acf1))
* lock GitHub Actions dependencies with actions.lock ([#240](https://github.com/suree33/gh-pr-todo/issues/240)) ([77175ae](https://github.com/suree33/gh-pr-todo/commit/77175aee440fa7339d6b69c11fdc116fe111e10c))
* **release:** publish Nix cache on every main push ([#238](https://github.com/suree33/gh-pr-todo/issues/238)) ([8abe8fe](https://github.com/suree33/gh-pr-todo/commit/8abe8fe5e48c1a771c6c1b93de201e361243a97d))

## [2.0.4](https://github.com/suree33/gh-pr-todo/compare/v2.0.3...v2.0.4) (2026-12-28)


### Miscellaneous Chores

* **nix:** add flake package for Linux and macOS ([#236](https://github.com/suree33/gh-pr-todo/issues/236)) ([c95c4b6](https://github.com/suree33/gh-pr-todo/commit/c95c4b6ba8394a2ac0fb50d08e78fe2a954ee66e))

## [2.0.3](https://github.com/suree33/gh-pr-todo/compare/v2.0.2...v2.0.3) (2026-12-19)


### Miscellaneous Chores

* **deps:** bump golang.org/x/term from 0.48.0 to 0.49.0 ([#233](https://github.com/suree33/gh-pr-todo/issues/233)) ([3801c1a](https://github.com/suree33/gh-pr-todo/commit/3801c1ae608f3c3af25e4db22fd777e714b54336))

## [2.0.2](https://github.com/suree33/gh-pr-todo/compare/v2.0.1...v2.0.2) (2026-12-11)


### Miscellaneous Chores

* **deps:** bump github.com/bmatcuk/doublestar/v4 from 4.9.2 to 4.10.7 ([#229](https://github.com/suree33/gh-pr-todo/issues/229)) ([0d86745](https://github.com/suree33/gh-pr-todo/commit/0d867452156cae8189ab2f7df72421615169fb90))
* **deps:** bump github.com/cli/go-gh/v2 from 2.17.0 to 2.17.1 ([#232](https://github.com/suree33/gh-pr-todo/issues/232)) ([905e447](https://github.com/suree33/gh-pr-todo/commit/905e44702c901c6acb0fa0751146d0ebb95947be))
* **deps:** pin Dependabot commit prefix to chore(deps) ([#230](https://github.com/suree33/gh-pr-todo/issues/230)) ([57afbe0](https://github.com/suree33/gh-pr-todo/commit/57afbe0c010cf61caef5a81ea9fddde0d0e3f6cd))

## [2.0.1](https://github.com/suree33/gh-pr-todo/compare/v2.0.0...v2.0.1) (2026-12-10)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#228](https://github.com/suree33/gh-pr-todo/issues/228)) ([4c97800](https://github.com/suree33/gh-pr-todo/commit/4c97800fc840432d0819bca1a40a8429ce1be6ed))
* replace agent-facing prose with lint and CI checks ([#224](https://github.com/suree33/gh-pr-todo/issues/224)) ([76ec25d](https://github.com/suree33/gh-pr-todo/commit/76ec25d0550b1105c83355d29ae018c1aec62be0))

## [2.0.0](https://github.com/suree33/gh-pr-todo/compare/v1.3.0...v2.0.0) (2026-12-03)


### ⚠ BREAKING CHANGES

* **config:** remote config no longer reads the PR head revision's .gh-pr-todo.yml or .github/gh-pr-todo.yml unless --use-head-config is passed. Precedence is now base > default branch > global, and head > base > default branch > global with the flag.

### Features

* **config:** prefer base config over PR head by default ([#221](https://github.com/suree33/gh-pr-todo/issues/221)) ([e430e78](https://github.com/suree33/gh-pr-todo/commit/e430e78cc5793ce612afc63425242e9ebc66ebf6))


### Miscellaneous Chores

* warm gh-pr-todo action cache on release ([#222](https://github.com/suree33/gh-pr-todo/issues/222)) ([d97ac68](https://github.com/suree33/gh-pr-todo/commit/d97ac68fcf7a78cd5d883fd7b924d1717a2e519e))

## [1.3.0](https://github.com/suree33/gh-pr-todo/compare/v1.2.0...v1.3.0) (2026-12-02)


### Features

* **output:** add JSON file output option ([#213](https://github.com/suree33/gh-pr-todo/issues/213)) ([5d24459](https://github.com/suree33/gh-pr-todo/commit/5d244599913dd5d371269545f7886df6f43fbee4))


### Bug Fixes

* **detect:** detect markers in comment bodies ([#220](https://github.com/suree33/gh-pr-todo/issues/220)) ([9912c25](https://github.com/suree33/gh-pr-todo/commit/9912c25e173080470547daf52ad6f8bc7550a64a))


### Refactoring

* **github:** pin scans to one revision snapshot ([#214](https://github.com/suree33/gh-pr-todo/issues/214)) ([7b476db](https://github.com/suree33/gh-pr-todo/commit/7b476db38ae59729d406f6da662c7b2ee6643984))
* separate CLI scan and parsing layers ([#205](https://github.com/suree33/gh-pr-todo/issues/205)) ([627aa6d](https://github.com/suree33/gh-pr-todo/commit/627aa6d7625cf13249bf1d1dfcdff6fb51b7b0bd))


### Miscellaneous Chores

* **build:** separate cross-build cache key ([#212](https://github.com/suree33/gh-pr-todo/issues/212)) ([835b67c](https://github.com/suree33/gh-pr-todo/commit/835b67c6c155a03bca4dc5ba2081559a11caa02c))

## [1.2.0](https://github.com/suree33/gh-pr-todo/compare/v1.1.22...v1.2.0) (2026-12-01)


### Features

* **config:** add path exclusions for TODO findings ([#201](https://github.com/suree33/gh-pr-todo/issues/201)) ([ec09cc1](https://github.com/suree33/gh-pr-todo/commit/ec09cc1a829df2d19994cb216f5c9bc131c4b114))
* **output:** add machine-readable JSON mode ([#202](https://github.com/suree33/gh-pr-todo/issues/202)) ([3fe7d38](https://github.com/suree33/gh-pr-todo/commit/3fe7d388f5df5ee1c92d343e4da43179f4ed32f6))


### Performance Improvements

* **github:** reuse REST clients within a scan ([#203](https://github.com/suree33/gh-pr-todo/issues/203)) ([8e7bf02](https://github.com/suree33/gh-pr-todo/commit/8e7bf023575f413d2deb9cdd850eb63b2139b1b8))


### Miscellaneous Chores

* drop macOS runners and build release targets as parallel steps ([#209](https://github.com/suree33/gh-pr-todo/issues/209)) ([0ef2676](https://github.com/suree33/gh-pr-todo/commit/0ef2676b8abebc8fef803ec42afe23d295d59135))
* run build and test without waiting for lint ([#210](https://github.com/suree33/gh-pr-todo/issues/210)) ([e345135](https://github.com/suree33/gh-pr-todo/commit/e345135c3f4cf399f96a6540ad852122c28825d5))

## [1.1.22](https://github.com/suree33/gh-pr-todo/compare/v1.1.21...v1.1.22) (2026-12-01)


### Bug Fixes

* **cli:** print argument errors and usage to stderr ([#192](https://github.com/suree33/gh-pr-todo/issues/192)) ([905c2b6](https://github.com/suree33/gh-pr-todo/commit/905c2b6ec1bcafd68a0157204d6f2664c9407920))
* **config:** reject unknown top-level keys in config files ([217b4d3](https://github.com/suree33/gh-pr-todo/commit/217b4d3190a6a1c8b7ae00424b0e4d2700b55427))
* **github:** resolve PR head repositories on older gh ([#191](https://github.com/suree33/gh-pr-todo/issues/191)) ([04f6387](https://github.com/suree33/gh-pr-todo/commit/04f63877f5cb1fb2cd74909a7a065a0741f453ec))
* harden init, config, output, and fetch diagnostics ([#200](https://github.com/suree33/gh-pr-todo/issues/200)) ([07ea403](https://github.com/suree33/gh-pr-todo/commit/07ea403ea2e3b1cbc4e0117e75991ef7df3815ba))
* **output:** escape workflow command prefixes ([#204](https://github.com/suree33/gh-pr-todo/issues/204)) ([db85a81](https://github.com/suree33/gh-pr-todo/commit/db85a81b04034bb8e3346ae7ce68ba78026850c6))
* **parser:** detect TODOs in quoted diff paths ([#193](https://github.com/suree33/gh-pr-todo/issues/193)) ([398e3df](https://github.com/suree33/gh-pr-todo/commit/398e3dfb9b472813d022a5ed92a82ce4e0850577))


### Performance Improvements

* **config:** skip duplicate remote refs ([#190](https://github.com/suree33/gh-pr-todo/issues/190)) ([de391ad](https://github.com/suree33/gh-pr-todo/commit/de391ad6659ff322075a36a227d601e7edf85c88))


### Miscellaneous Chores

* **deps:** bump golang.org/x/term from 0.47.0 to 0.48.0 ([#207](https://github.com/suree33/gh-pr-todo/issues/207)) ([9f6d9b8](https://github.com/suree33/gh-pr-todo/commit/9f6d9b8951fc4fc3c1fcb45d53cfda3db0f077e1))
* **workflow:** pin actionlint image version ([#189](https://github.com/suree33/gh-pr-todo/issues/189)) ([fde7f72](https://github.com/suree33/gh-pr-todo/commit/fde7f729a72dc276bd7e87d82ecb6c8567892373))

## [1.1.21](https://github.com/suree33/gh-pr-todo/compare/v1.1.20...v1.1.21) (2026-11-28)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#187](https://github.com/suree33/gh-pr-todo/issues/187)) ([b0d1f5f](https://github.com/suree33/gh-pr-todo/commit/b0d1f5f4369fa01fa4447be8a8201676d5d386f4))

## [1.1.20](https://github.com/suree33/gh-pr-todo/compare/v1.1.19...v1.1.20) (2026-11-17)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#185](https://github.com/suree33/gh-pr-todo/issues/185)) ([579b6d4](https://github.com/suree33/gh-pr-todo/commit/579b6d428ddaca949aed375286b12f64a6af0698))
* **deps:** bump github.com/spf13/pflag from 1.0.10 to 1.1.0 ([#184](https://github.com/suree33/gh-pr-todo/issues/184)) ([4a760e0](https://github.com/suree33/gh-pr-todo/commit/4a760e08a606dc6a196d195ada512cb67cae09fd))

## [1.1.19](https://github.com/Suree33/gh-pr-todo/compare/v1.1.18...v1.1.19) (2026-10-28)


### Miscellaneous Chores

* **deps:** bump github.com/cli/go-gh/v2 from 2.16.2 to 2.17.0 ([#182](https://github.com/Suree33/gh-pr-todo/issues/182)) ([2711321](https://github.com/Suree33/gh-pr-todo/commit/271132154ff6518c4f53f948a92b2f38880fe8bc))

## [1.1.18](https://github.com/Suree33/gh-pr-todo/compare/v1.1.17...v1.1.18) (2026-10-22)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#180](https://github.com/Suree33/gh-pr-todo/issues/180)) ([8cef470](https://github.com/Suree33/gh-pr-todo/commit/8cef4700a603a4d2b45a849c5e40aff88c4073e1))

## [1.1.17](https://github.com/Suree33/gh-pr-todo/compare/v1.1.16...v1.1.17) (2026-10-17)


### Miscellaneous Chores

* **deps:** bump github.com/cli/go-gh/v2 from 2.16.1 to 2.16.2 ([#178](https://github.com/Suree33/gh-pr-todo/issues/178)) ([6dd53be](https://github.com/Suree33/gh-pr-todo/commit/6dd53beec33b439150edf7cfa93bce62c83bf784))

## [1.1.16](https://github.com/Suree33/gh-pr-todo/compare/v1.1.15...v1.1.16) (2026-10-05)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#176](https://github.com/Suree33/gh-pr-todo/issues/176)) ([e77e333](https://github.com/Suree33/gh-pr-todo/commit/e77e3332c98b5725126bde100f902a9d5f8fa2e8))

## [1.1.15](https://github.com/Suree33/gh-pr-todo/compare/v1.1.14...v1.1.15) (2026-09-24)


### Miscellaneous Chores

* **deps:** bump github.com/cli/go-gh/v2 from 2.16.0 to 2.16.1 ([#172](https://github.com/Suree33/gh-pr-todo/issues/172)) ([1c09ed0](https://github.com/Suree33/gh-pr-todo/commit/1c09ed013fbf7c5498ff33d9fd72196f0fd5b75e))

## [1.1.14](https://github.com/Suree33/gh-pr-todo/compare/v1.1.13...v1.1.14) (2026-09-14)


### Miscellaneous Chores

* **deps:** bump github.com/cli/go-gh/v2 from 2.15.0 to 2.16.0 ([#169](https://github.com/Suree33/gh-pr-todo/issues/169)) ([e40bb74](https://github.com/Suree33/gh-pr-todo/commit/e40bb7462877c1cc54597fca7bd7a5f12fd3f205))
* **deps:** bump github.com/odvcencio/gotreesitter ([#171](https://github.com/Suree33/gh-pr-todo/issues/171)) ([b78939e](https://github.com/Suree33/gh-pr-todo/commit/b78939e73f9fcd6e80cf926bf6a550f7eee5cae1))

## [1.1.13](https://github.com/Suree33/gh-pr-todo/compare/v1.1.12...v1.1.13) (2026-09-10)


### Miscellaneous Chores

* **deps:** bump github.com/cli/go-gh/v2 from 2.13.0 to 2.15.0 ([#167](https://github.com/Suree33/gh-pr-todo/issues/167)) ([9cfc670](https://github.com/Suree33/gh-pr-todo/commit/9cfc6708daa395abe5a7dd80ce6222ee09b26f1e))

## [1.1.12](https://github.com/Suree33/gh-pr-todo/compare/v1.1.11...v1.1.12) (2026-08-23)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#165](https://github.com/Suree33/gh-pr-todo/issues/165)) ([fc40633](https://github.com/Suree33/gh-pr-todo/commit/fc4063395066a8c5ea863ad8c79bbc390a0d48b3))

## [1.1.11](https://github.com/Suree33/gh-pr-todo/compare/v1.1.10...v1.1.11) (2026-08-12)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#159](https://github.com/Suree33/gh-pr-todo/issues/159)) ([4298225](https://github.com/Suree33/gh-pr-todo/commit/42982258ffc25cbbfa8b10ad42b9bd38486934a6))

## [1.1.10](https://github.com/Suree33/gh-pr-todo/compare/v1.1.9...v1.1.10) (2026-08-11)


### Performance Improvements

* **github:** fetch file contents without gh subprocesses ([#155](https://github.com/Suree33/gh-pr-todo/issues/155)) ([f46b12f](https://github.com/Suree33/gh-pr-todo/commit/f46b12fe50a98eb213e4bee1fff84ad43cbb5988))
* **parser:** reuse tree-sitter parser pools ([#154](https://github.com/Suree33/gh-pr-todo/issues/154)) ([49f235b](https://github.com/Suree33/gh-pr-todo/commit/49f235b9a55cba24e25b392f3b87609ff087155e))
* **parser:** skip unnecessary content fetches ([#153](https://github.com/Suree33/gh-pr-todo/issues/153)) ([3f2bb9c](https://github.com/Suree33/gh-pr-todo/commit/3f2bb9c1292e451d5fe68d39c5ad4bd312e81516))


### Miscellaneous Chores

* prepare repository for Amp orbs ([#158](https://github.com/Suree33/gh-pr-todo/issues/158)) ([a6dd3d3](https://github.com/Suree33/gh-pr-todo/commit/a6dd3d3763e1d705f89073dab149164b36f5e788))

## [1.1.9](https://github.com/Suree33/gh-pr-todo/compare/v1.1.8...v1.1.9) (2026-08-09)


### Performance Improvements

* **github:** fetch changed files concurrently ([#151](https://github.com/Suree33/gh-pr-todo/issues/151)) ([86a2614](https://github.com/Suree33/gh-pr-todo/commit/86a26147c37939b1747bbebe9c842057e198487c))

## [1.1.8](https://github.com/Suree33/gh-pr-todo/compare/v1.1.7...v1.1.8) (2026-08-05)


### GitHub Action

A dedicated GitHub Action is now available at [Suree33/gh-pr-todo-action](https://github.com/Suree33/gh-pr-todo-action).

```yaml
- uses: Suree33/gh-pr-todo-action@v1
```

### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#147](https://github.com/Suree33/gh-pr-todo/issues/147)) ([295ab99](https://github.com/Suree33/gh-pr-todo/commit/295ab998cad2a3d53232b1120806bd3567ed3573))
* use gh-pr-todo action ([#149](https://github.com/Suree33/gh-pr-todo/issues/149)) ([f3666b1](https://github.com/Suree33/gh-pr-todo/commit/f3666b1df8d900750cd5e62eaa8bce2881b38230))

## [1.1.7](https://github.com/Suree33/gh-pr-todo/compare/v1.1.6...v1.1.7) (2026-07-31)


### Miscellaneous Chores

* **deps:** bump actions/setup-go from 6.5.0 to 7.0.0 ([#139](https://github.com/Suree33/gh-pr-todo/issues/139)) ([a2a2e28](https://github.com/Suree33/gh-pr-todo/commit/a2a2e28994bb7135b930387ddd93dd3adc4a6c5e))
* **deps:** bump github.com/odvcencio/gotreesitter ([#132](https://github.com/Suree33/gh-pr-todo/issues/132)) ([623fad5](https://github.com/Suree33/gh-pr-todo/commit/623fad5d35d2e119dd1fd40869ecf301e3695c7b))
* **deps:** bump github.com/odvcencio/gotreesitter ([#145](https://github.com/Suree33/gh-pr-todo/issues/145)) ([a8c4552](https://github.com/Suree33/gh-pr-todo/commit/a8c45520480d20014086b60ab0fccf9c0563f06d))

## [1.1.6](https://github.com/Suree33/gh-pr-todo/compare/v1.1.5...v1.1.6) (2026-07-07)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#128](https://github.com/Suree33/gh-pr-todo/issues/128)) ([414c95c](https://github.com/Suree33/gh-pr-todo/commit/414c95cebae137cd67e8927513f2285f1fa10c55))
* **deps:** bump golangci/golangci-lint-action from 9.2.1 to 9.3.0 ([#129](https://github.com/Suree33/gh-pr-todo/issues/129)) ([4936503](https://github.com/Suree33/gh-pr-todo/commit/4936503a7861000583721abba007fab845518ad7))

## [1.1.5](https://github.com/Suree33/gh-pr-todo/compare/v1.1.4...v1.1.5) (2026-07-03)


### Miscellaneous Chores

* **deps:** bump actions/checkout from 6.0.3 to 7.0.0 ([#122](https://github.com/Suree33/gh-pr-todo/issues/122)) ([8cb067b](https://github.com/Suree33/gh-pr-todo/commit/8cb067b4b8eabea26feb33b71cf1429586721d3e))
* **deps:** bump actions/setup-go from 6 to 6.4.0 ([#123](https://github.com/Suree33/gh-pr-todo/issues/123)) ([7616fd8](https://github.com/Suree33/gh-pr-todo/commit/7616fd8e4a51a0bff2a44111e68c4d71518b066e))
* **deps:** bump actions/setup-go from 6.4.0 to 6.5.0 ([#125](https://github.com/Suree33/gh-pr-todo/issues/125)) ([b1dab92](https://github.com/Suree33/gh-pr-todo/commit/b1dab92bcc7425ea605c673b049cf8ac5468d251))
* **deps:** bump cli/gh-extension-precompile from 2 to 2.1.0 ([#120](https://github.com/Suree33/gh-pr-todo/issues/120)) ([63fc748](https://github.com/Suree33/gh-pr-todo/commit/63fc748e54d0f6306a555e797a729bc4f5b28adb))
* **deps:** bump cli/gh-extension-precompile from 2.1.0 to 2.2.0 ([#124](https://github.com/Suree33/gh-pr-todo/issues/124)) ([3760741](https://github.com/Suree33/gh-pr-todo/commit/3760741b80109a9b3554308b97cb5c2579ee531c))
* **deps:** bump github.com/odvcencio/gotreesitter ([#126](https://github.com/Suree33/gh-pr-todo/issues/126)) ([7309b2b](https://github.com/Suree33/gh-pr-todo/commit/7309b2b24a461e69fbaf2360e16f5f209db4dac0))
* **deps:** bump github.com/odvcencio/gotreesitter ([#127](https://github.com/Suree33/gh-pr-todo/issues/127)) ([8d68cec](https://github.com/Suree33/gh-pr-todo/commit/8d68cec279a2a51c4a0e48364e63da6cc32a8545))

## [1.1.4](https://github.com/Suree33/gh-pr-todo/compare/v1.1.3...v1.1.4) (2026-06-16)


### Miscellaneous Chores

* **deps:** bump actions/checkout from 6.0.2 to 6.0.3 ([#116](https://github.com/Suree33/gh-pr-todo/issues/116)) ([36c9d8c](https://github.com/Suree33/gh-pr-todo/commit/36c9d8cac5851a579bbadd20131a3ebd6811e468))
* **deps:** bump github.com/odvcencio/gotreesitter ([#119](https://github.com/Suree33/gh-pr-todo/issues/119)) ([8ad0d6b](https://github.com/Suree33/gh-pr-todo/commit/8ad0d6bafb0137d5cd210d72169baec69724b6db))

## [1.1.3](https://github.com/Suree33/gh-pr-todo/compare/v1.1.2...v1.1.3) (2026-06-03)


### Miscellaneous Chores

* **deps:** bump actions/checkout from 6 to 6.0.2 ([#114](https://github.com/Suree33/gh-pr-todo/issues/114)) ([b4708e7](https://github.com/Suree33/gh-pr-todo/commit/b4708e7dacd56991c7c5b64366afe3ab675c23ce))
* **deps:** bump github.com/odvcencio/gotreesitter ([#113](https://github.com/Suree33/gh-pr-todo/issues/113)) ([a0392a6](https://github.com/Suree33/gh-pr-todo/commit/a0392a6db0a50ce74b4ae1c5549bc239988766bf))
* **deps:** bump golangci/golangci-lint-action from 9.2.0 to 9.2.1 ([#111](https://github.com/Suree33/gh-pr-todo/issues/111)) ([425e85b](https://github.com/Suree33/gh-pr-todo/commit/425e85bb51a61dec405fb9d3d48f86111beb2330))

## [1.1.2](https://github.com/Suree33/gh-pr-todo/compare/v1.1.1...v1.1.2) (2026-05-26)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#109](https://github.com/Suree33/gh-pr-todo/issues/109)) ([5b33269](https://github.com/Suree33/gh-pr-todo/commit/5b3326957d13bee3349dc2975533832f8325b6d2))
* **deps:** bump golangci/golangci-lint-action from 9 to 9.2.0 ([#107](https://github.com/Suree33/gh-pr-todo/issues/107)) ([0a4cfee](https://github.com/Suree33/gh-pr-todo/commit/0a4cfeede5f788ea23abe7733c4fb46ebf4d6ad7))

## [1.1.1](https://github.com/Suree33/gh-pr-todo/compare/v1.1.0...v1.1.1) (2026-05-15)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#105](https://github.com/Suree33/gh-pr-todo/issues/105)) ([c1fdf96](https://github.com/Suree33/gh-pr-todo/commit/c1fdf96de938ab278b5ce9d9a09fc9a1d27fbb91))

## [1.1.0](https://github.com/Suree33/gh-pr-todo/compare/v1.0.2...v1.1.0) (2026-05-05)


### Features

* Added configurable TODO severity policies with config files, bucket lists, per-marker overrides, ignored marker types, shared config/policy resolution, and related CLI cleanup. ([#82](https://github.com/Suree33/gh-pr-todo/pull/82), [#85](https://github.com/Suree33/gh-pr-todo/pull/85), [#86](https://github.com/Suree33/gh-pr-todo/pull/86), [#91](https://github.com/Suree33/gh-pr-todo/pull/91), [#100](https://github.com/Suree33/gh-pr-todo/pull/100), [#101](https://github.com/Suree33/gh-pr-todo/pull/101), [#104](https://github.com/Suree33/gh-pr-todo/pull/104))
* Added `gh pr-todo init` for creating configuration files, with interactive location selection, non-interactive targets, and a dedicated init workflow. ([#87](https://github.com/Suree33/gh-pr-todo/pull/87), [#92](https://github.com/Suree33/gh-pr-todo/pull/92), [#93](https://github.com/Suree33/gh-pr-todo/pull/93), [#102](https://github.com/Suree33/gh-pr-todo/pull/102))


### Refactoring

* Deduplicated GitHub raw file content fetching. ([#99](https://github.com/Suree33/gh-pr-todo/pull/99))


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter ([#103](https://github.com/Suree33/gh-pr-todo/issues/103)) ([5cdf90d](https://github.com/Suree33/gh-pr-todo/commit/5cdf90da5aba2e8425290ca122b8a89ce426b583))

## [1.0.2](https://github.com/Suree33/gh-pr-todo/compare/v1.0.1...v1.0.2) (2026-05-03)


### Refactoring

* **todo-type:** introduce policy-based severity model ([#79](https://github.com/Suree33/gh-pr-todo/issues/79)) ([982509b](https://github.com/Suree33/gh-pr-todo/commit/982509bca90202794bac4fe81203d6b166657d8d))


### Miscellaneous Chores

* **workflow:** run gh pr-todo on pull requests ([#80](https://github.com/Suree33/gh-pr-todo/issues/80)) ([09f50d9](https://github.com/Suree33/gh-pr-todo/commit/09f50d9e2ec006f7da536f3956c904c337dc3a82))

## [1.0.1](https://github.com/Suree33/gh-pr-todo/compare/v1.0.0...v1.0.1) (2026-05-03)


### Bug Fixes

* **todo-type:** fail only on warning-level TODOs in CI ([d85df97](https://github.com/Suree33/gh-pr-todo/commit/d85df97c36d3f9d3d3c0136cee52940549aa45bd))

## [1.0.0](https://github.com/Suree33/gh-pr-todo/compare/v0.5.2...v1.0.0) (2026-05-02)


### ⚠ BREAKING CHANGES

* **release:** remove bump-minor-pre-major=true for v1.0.0 release

### Features

* **ci:** exit non-zero when TODOs are detected in CI environment ([#70](https://github.com/Suree33/gh-pr-todo/issues/70)) ([7a93610](https://github.com/Suree33/gh-pr-todo/commit/7a936105f59f28afa4dcc4f436ee9ebbab54e359))
* **output:** emit GitHub Actions workflow commands for TODOs ([#72](https://github.com/Suree33/gh-pr-todo/issues/72)) ([65700bc](https://github.com/Suree33/gh-pr-todo/commit/65700bc0ac30da1316282cc61ede6f120288a445))


### Miscellaneous Chores

* **deps:** bump googleapis/release-please-action from 4.4.1 to 5.0.0 ([#59](https://github.com/Suree33/gh-pr-todo/issues/59)) ([a463eb2](https://github.com/Suree33/gh-pr-todo/commit/a463eb2002574fbb4964d28b76c9e7407604bdc6))
* **release:** remove bump-minor-pre-major=true for v1.0.0 release ([8f96e40](https://github.com/Suree33/gh-pr-todo/commit/8f96e4027b6f28598a4eb4a9888df990126096dd))
* **workflow:** add actionlint job and refactor CI with YAML anchors ([#69](https://github.com/Suree33/gh-pr-todo/issues/69)) ([46879bc](https://github.com/Suree33/gh-pr-todo/commit/46879bcd1332aff1545d33be85db9b220d9b9056))

## [0.5.2](https://github.com/Suree33/gh-pr-todo/compare/v0.5.1...v0.5.2) (2026-04-28)


### Miscellaneous Chores

* **deps:** bump github.com/odvcencio/gotreesitter from 0.12.2 to 0.15.2 ([#58](https://github.com/Suree33/gh-pr-todo/issues/58)) ([7b82bd7](https://github.com/Suree33/gh-pr-todo/commit/7b82bd71335fd8f5965a74e0d2dfd01c52050cd7))
* update release-please config to refine sections ([#56](https://github.com/Suree33/gh-pr-todo/issues/56)) ([4a86e68](https://github.com/Suree33/gh-pr-todo/commit/4a86e6854238c37b6298d5b7260fd898b1acf59e))

## [0.5.1](https://github.com/Suree33/gh-pr-todo/compare/v0.5.0...v0.5.1) (2026-04-23)


### Documentation

* **README:** add downloads badge ([#43](https://github.com/Suree33/gh-pr-todo/issues/43)) ([62f070b](https://github.com/Suree33/gh-pr-todo/commit/62f070bdd3e55966e91370198a96a58f2ec6e050))


### Refactoring

* split main.go into internal/github, internal/output, and parser helpers ([#52](https://github.com/Suree33/gh-pr-todo/issues/52)) ([8dae986](https://github.com/Suree33/gh-pr-todo/commit/8dae9866ad4550f5ceb4e0e861cabc96cdde733f))


### Miscellaneous Chores

* **deps:** bump googleapis/release-please-action from 4 to 4.4.1 ([#51](https://github.com/Suree33/gh-pr-todo/issues/51)) ([de000e5](https://github.com/Suree33/gh-pr-todo/commit/de000e573be15647789ca0f9534b55c76ab2d7cf))
* **release:** revert PR [#37](https://github.com/Suree33/gh-pr-todo/issues/37) ([#45](https://github.com/Suree33/gh-pr-todo/issues/45)) ([4d6b6b4](https://github.com/Suree33/gh-pr-todo/commit/4d6b6b4595a2b7ab222fa00cef4bc76a004f5df9))

## [0.5.0](https://github.com/Suree33/gh-pr-todo/compare/v0.4.1...v0.5.0) (2026-04-01)


### Features

* **parser:** add Tree-sitter integration for syntax-aware TODO detection ([#40](https://github.com/Suree33/gh-pr-todo/issues/40)) ([0097b7c](https://github.com/Suree33/gh-pr-todo/commit/0097b7cf996f032af9fb7db90233111a63e064d6))


### Documentation

* add AGENTS.md ([#38](https://github.com/Suree33/gh-pr-todo/issues/38)) ([049f880](https://github.com/Suree33/gh-pr-todo/commit/049f880824ce9eebabb4dfd36d90beabbaa60f0a))


### Miscellaneous Chores

* remove bump-patch-for-minor-pre-major from release-please config ([#42](https://github.com/Suree33/gh-pr-todo/issues/42)) ([c7d0f14](https://github.com/Suree33/gh-pr-todo/commit/c7d0f14f19d17abf5d09d56a9aa6006fd1bcbf9f))

## [0.4.1](https://github.com/Suree33/gh-pr-todo/compare/v0.4.0...v0.4.1) (2026-03-30)


### CI

* refactor ([#29](https://github.com/Suree33/gh-pr-todo/issues/29)) ([d7fe849](https://github.com/Suree33/gh-pr-todo/commit/d7fe849a7110a54ae87de8389f79ae1106f355cc))


### Miscellaneous Chores

* add release-please ([#34](https://github.com/Suree33/gh-pr-todo/issues/34)) ([41e9b81](https://github.com/Suree33/gh-pr-todo/commit/41e9b813ea64b701d5a7067810142e66b1d06898))
* **ci:** add changelog-sections to release-please-config ([#36](https://github.com/Suree33/gh-pr-todo/issues/36)) ([9615d2d](https://github.com/Suree33/gh-pr-todo/commit/9615d2dbb6bbcce4eb98182a248063a269eb0cce))
* **dependabot:** add github-actions ([#31](https://github.com/Suree33/gh-pr-todo/issues/31)) ([77dc50f](https://github.com/Suree33/gh-pr-todo/commit/77dc50f8084d068753bb1159c001102900cf32ee))
* **dependabot:** remove cooldown.semver-major-days ([53e1087](https://github.com/Suree33/gh-pr-todo/commit/53e1087d3e9819668a486254044144e9e3c507aa))
* **deps:** bump actions/checkout from 5 to 6 ([#33](https://github.com/Suree33/gh-pr-todo/issues/33)) ([63cf10f](https://github.com/Suree33/gh-pr-todo/commit/63cf10fd9f70e3c8d3fe022a9101091eaa63ed11))
* **deps:** bump github.com/cli/go-gh/v2 from 2.12.2 to 2.13.0 ([8ad4099](https://github.com/Suree33/gh-pr-todo/commit/8ad40996e81b0f56db96496299950995511e39b2))
* **deps:** bump github.com/cli/go-gh/v2 from 2.12.2 to 2.13.0 ([eff1adc](https://github.com/Suree33/gh-pr-todo/commit/eff1adcff8d135e1bf69c900b62f369ba77424cb))
* **deps:** bump github.com/fatih/color from 1.18.0 to 1.19.0 ([#30](https://github.com/Suree33/gh-pr-todo/issues/30)) ([cbb4e1c](https://github.com/Suree33/gh-pr-todo/commit/cbb4e1cd7dd21fba2f2c9ac3e4d36066c1566a1e))
* replace github_token with GitHub App Token ([#37](https://github.com/Suree33/gh-pr-todo/issues/37)) ([a199229](https://github.com/Suree33/gh-pr-todo/commit/a199229746d95ffac7edf921c8dbedbee66706a5))

## [0.4.0](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.4.0) (2025-11-08)

### Features

- improve error handling ([#25](https://github.com/Suree33/gh-pr-todo/pull/25))

## [0.3.1](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.3.1) (2025-10-09)

### Miscellaneous Chores

- bump `github.com/spf13/pflag` from `1.0.7` to `1.0.10` ([#22](https://github.com/Suree33/gh-pr-todo/pull/22))
- update dependabot configuration to run daily and set cooldown periods ([#23](https://github.com/Suree33/gh-pr-todo/pull/23))

## [0.3.0](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.3.0) (2025-09-05)

### Features

- add `--group-by` ([#20](https://github.com/Suree33/gh-pr-todo/pull/20))

### Miscellaneous Chores

- upgrade Go ([#21](https://github.com/Suree33/gh-pr-todo/pull/21))

## [0.2.1](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.2.1) (2025-08-26)

### Bug Fixes

- show `0` when no TODOs are found ([#18](https://github.com/Suree33/gh-pr-todo/pull/18))

## [0.2.0](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.2.0) (2025-08-26)

### Features

- add `--name-only` ([#15](https://github.com/Suree33/gh-pr-todo/pull/15))
- add `--count` and fix usage ([#16](https://github.com/Suree33/gh-pr-todo/pull/16))

### Documentation

- add badges to `README` ([#12](https://github.com/Suree33/gh-pr-todo/pull/12))
- align `README` with implementation ([#14](https://github.com/Suree33/gh-pr-todo/pull/14))
- update `README` ([#17](https://github.com/Suree33/gh-pr-todo/pull/17))

### CI

- add permissions to CI workflow ([#13](https://github.com/Suree33/gh-pr-todo/pull/13))

## [0.1.0](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.1.0) (2025-08-21)

### Features

- add flags to specify repository and pull request ([#8](https://github.com/Suree33/gh-pr-todo/pull/8))

### Documentation

- add command line argument documentation to `README` ([#9](https://github.com/Suree33/gh-pr-todo/pull/9))

### Refactoring

- replace `flag` with `pflag` and improve argument validation ([#10](https://github.com/Suree33/gh-pr-todo/pull/10))

### CI

- add CI workflow ([#7](https://github.com/Suree33/gh-pr-todo/pull/7))

## [0.0.2](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.0.2) (2025-08-19)

### Miscellaneous Chores

- migrate Go version ([#2](https://github.com/Suree33/gh-pr-todo/pull/2))
- add Dependabot version updates ([#3](https://github.com/Suree33/gh-pr-todo/pull/3))

## [0.0.1](https://github.com/Suree33/gh-pr-todo/releases/tag/v0.0.1) (2025-08-19)

### Features

- implement main feature ([#1](https://github.com/Suree33/gh-pr-todo/pull/1))
