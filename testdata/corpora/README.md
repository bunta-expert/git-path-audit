# Adversarial corpus

Normal test runs construct hostile raw paths in source code so the corpus remains portable across filesystems. The committed seeds cover:

- CSI/OSC-looking escape bytes, CR/LF/tab, and invalid UTF-8;
- bidi overrides/isolates and the bounded invisible-format set;
- Windows forbidden, control, reserved, and trailing names;
- option-looking names, URI delimiters, and percent signs;
- Korean NFC/NFD and ASCII/Unicode case collision groups.

See `internal/pathmodel/path_test.go`, `internal/rules/rules_test.go`, `internal/report/report_test.go`, and the golden reports. Impossible host names enter through pure APIs or `stdin0`; tests never require creating them on disk.
