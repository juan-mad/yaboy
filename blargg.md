# Blargg CPU instruction tests

- [ ] `cpu_instrs.gb` (combined ROM)
- [x] `01-special`
- [x] `02-interrupts`
- [x] `03-op sp,hl`
- [x] `04-op r,imm`
- [x] `05-op rp`
- [x] `06-ld r,r`
- [x] `07-jr,jp,call,ret,rst`
- [x] `08-misc instrs`
- [x] `09-op r,r`
- [x] `10-bit ops`
- [x] `11-op a,(hl)`

## Failed and incomplete runs

### `cpu_instrs.gb`

The harness rejected the ROM before execution, so there was no serial output.

```text
ROM is 65536 bytes and needs cartridge mapping
```
