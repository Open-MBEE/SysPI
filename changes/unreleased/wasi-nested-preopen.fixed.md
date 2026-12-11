- The WASI build works again in a workspace the host preopens below the root, such as
  `/work/project`: `syspi verify` and `syspi dependency-sources` failed there in 0.3.1 with
  `lstat /work`, because resolving the project path read directories above the preopen.
