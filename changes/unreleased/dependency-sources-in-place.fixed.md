- `syspi dependency-sources` reads dependency models in place instead of staging them in a
  temporary directory: the WASI build no longer needs a writable temporary directory, and two
  archive members whose paths differ only by case keep their own text on a case-insensitive
  filesystem. It also takes `-offline` and `-q`, as every project command does.
