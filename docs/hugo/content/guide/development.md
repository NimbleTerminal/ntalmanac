---
title: "Development"
weight: 110
---

# Development

The repository uses [Task](https://taskfile.dev). `task list` prints every task.

## Checks

```sh
task ci           # formatting, vet on six targets, tests, the js/wasm build, the native build
task test-race    # the tests under the race detector
task fuzz-smoke   # every fuzz target for five seconds
```

`task ci` must pass before a change is committed. The library has no dependencies outside the standard library; the demos in `examples/` are a separate Go module so that stays true.

## The demos

```sh
task run-tidechart   # also run-skydome, run-celnav, run-zodiac
task web:serve       # build the WebAssembly gallery and serve it at http://127.0.0.1:8018
task screenshots     # redraw docs/images from the demos' own render tests
```

## This guide

The guide is a [Hugo](https://gohugo.io) site in `docs/hugo`, using the hugo-book theme as a git submodule. It needs Hugo with a Sass compiler: either the extended build, which has one built in, or a current Hugo with [Dart Sass](https://gohugo.io/functions/css/sass/#dart-sass) installed (`brew install dart-sass`). Dart Sass prints deprecation warnings about the theme's `@import` rules; they are harmless.

```sh
git submodule update --init   # fetch the theme, once
task docs:hugo:serve          # serve the guide while editing it
task docs:hugo:build          # build it into docs/hugo/public
task web:site                 # the gallery with the guide at its /docs/, as Pages serves them
```

`guide_test.go` in the repository root runs the guide's examples and fails if a page's printed output no longer matches what the library produces. When you change an example, change it there too.

## The station pack

`task stations:update` runs `cmd/ntstations`, which downloads NOAA's harmonic stations and rewrites `tide/noaa/stations.ntpack`, its `SOURCE.md` and the Stamford test data. It is the only code in the repository that uses the network, and nothing else runs it. The [README](https://github.com/NimbleTerminal/ntalmanac/blob/main/README.md#open-collaboration) describes its flags.
