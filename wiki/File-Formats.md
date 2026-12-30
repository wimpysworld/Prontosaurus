This page is for developers. It shows where the notes and the code for each kind of file are. The notes stay beside the test files, so that they change together with the code.

| Files | What the file is | Go package | Notes |
| --- | --- | --- | --- |
| `.ccf` | One binary file, with records that point to each other by offset | [`internal/ccf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/ccf) | [Classic notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/ccf/testdata/reference/README.md) |
| `.pcf` | A ZIP archive with one XML file, its images and a comment | [`internal/pcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf) | [Pronto NG notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf/testdata/reference/README.md) |
| `.bin` | The raw data of a Pronto NG remote, as **Back Up** saves it | [`internal/ngdata`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/ngdata) | [Raw data notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/ngdata/testdata/reference/README.md) |
| `.ncf` | As `.pcf` | [`internal/pcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf) | [ProntoNEO notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf/testdata/reference/README.md#prontoneo-reference-example) |
| `.icf` | As `.pcf` | [`internal/pcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf) | [iPronto notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf/testdata/reference/README.md#ipronto-reference-example) |
| `.xcf` 4.1 | As `.pcf` | [`internal/pcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf) | [Version 4.1 notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/pcf/testdata/reference/README.md#version-41-reference-example) |
| `.xcf` 5.0 to 6.1 | A ZIP archive with one XML file, its images and a comment | [`internal/xcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/xcf) | [Professional notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/xcf/testdata/reference/README.md) |
| `.mcf`, `.mtf` | A SQLite 3 database | [`internal/mcf`](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/mcf) | [TSU9200 notes](https://github.com/wimpysworld/Prontosaurus/blob/main/internal/mcf/testdata/reference/README.md) |

## How sure the notes are

No public vendor specification covers all of these formats. The notes come from real files and from other programs, and they say where each statement comes from. The real files have no licence, so they are not in the repository. The test files are examples that we made.

## Rules for a change

- A file that is saved without an edit stays identical, byte for byte.
- Prontosaurus keeps data that it does not understand, and refuses an edit that can lose it.
- A script beside the notes writes each example. Change the script, not the example.

[AGENTS.md](https://github.com/wimpysworld/Prontosaurus/blob/main/AGENTS.md) has the full rules and the check for each type of change.

## Help with a format

A file from a real remote is the best evidence. We have no TSU9200 project from a real remote, and no file that its owner confirms as an RU1000, which uses `.icf` files.

> [!WARNING]
> Do not attach a configuration file to a public issue. A Professional file can hold your Wi-Fi password in clear text. Open an issue that names your model and the program that saved the file.
