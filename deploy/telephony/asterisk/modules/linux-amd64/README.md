# chan_quectel.so for linux/amd64

This prebuilt module is provided for the telephony bundle only.

| Property | Value |
| --- | --- |
| Asterisk | 22.5.2 |
| Platform | Linux amd64 (x86_64) |
| Module version | 1.1, revision `43gh=47cg` |
| SHA-256 | `bd31efabfd5fcf5437215b39dd71452780c6299815e7a93d92899b146f8b018f` |

It dynamically requires `libsqlite3.so.0`, `libasound.so.2`, and glibc. It must not be copied to an arm host or to a different Asterisk ABI. `install.sh` verifies the platform and Asterisk version before installing it.

## License and source

`chan_quectel` is GPL-2.0. Its complete corresponding source and license are included in [`source/`](source/), from [IchthysMaranatha/asterisk-chan-quectel](https://github.com/IchthysMaranatha/asterisk-chan-quectel) commit `3d45c7f072131296a7e3c1a4faf5bb18751dbd87`.
