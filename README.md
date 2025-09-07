# nodeman

Simple Node.js version manager prototype written in Go.

Usage (after building):

  nodeman install 20.5.1    # downloads Windows x64 zip and installs
  nodeman list              # lists installed versions
  nodeman ls-remote         # lists recent remote node versions
  nodeman use 20.5.1        # set current version

Notes:
- This is a minimal prototype focused on Windows x64 zip installs.
- You can change the install path by setting NODMAN_DIR environment variable.
