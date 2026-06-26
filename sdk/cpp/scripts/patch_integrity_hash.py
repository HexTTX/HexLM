import sys, os, hashlib, hmac

dll_path = sys.argv[1]
if not os.path.exists(dll_path):
    print(f"File not found: {dll_path}", file=sys.stderr)
    sys.exit(1)

with open(dll_path, 'rb') as f:
    data = bytearray(f.read())

if data[0:2] != b'MZ':
    print("Not a valid PE file", file=sys.stderr)
    sys.exit(1)

e_lfanew = int.from_bytes(data[0x3C:0x40], 'little')
if data[e_lfanew:e_lfanew+4] != b'PE\x00\x00':
    print("No PE signature", file=sys.stderr)
    sys.exit(1)

num_sects = int.from_bytes(data[e_lfanew+6:e_lfanew+8], 'little')
opt_hdr_size = int.from_bytes(data[e_lfanew+20:e_lfanew+22], 'little')
first_sect = e_lfanew + 24 + opt_hdr_size

text_va = text_size = text_offset = 0
for i in range(num_sects):
    s = first_sect + i * 40
    name = data[s:s+8].split(b'\x00')[0].decode('ascii', errors='replace')
    if name == '.text':
        text_va = int.from_bytes(data[s+12:s+16], 'little')
        text_size = int.from_bytes(data[s+16:s+20], 'little')
        text_offset = int.from_bytes(data[s+20:s+24], 'little')
        break

if text_size == 0:
    print("No .text section", file=sys.stderr)
    sys.exit(1)

text_data = data[text_offset:text_offset+text_size]
expected = hmac.new(bytes(text_data), b"xlm_runtime_integrity", hashlib.sha256).hexdigest()
print(f"hash={expected}")

placeholder = b"0000000000000000000000000000000000000000000000000000000000000000"
idx = data.find(placeholder)
if idx < 0:
    # Already patched, verify
    data_str = data.decode('latin-1')
    import re
    for m in re.finditer('[0-9a-f]{64}', data_str):
        h = m.group(0)
        if h != "0000000000000000000000000000000000000000000000000000000000000000":
            if h == expected:
                sys.exit(0)
            else:
                print(f"MISMATCH existing={h}", file=sys.stderr)
                sys.exit(1)
    print("No hash found", file=sys.stderr)
    sys.exit(1)

data[idx:idx+64] = expected.encode('ascii')
with open(dll_path, 'wb') as f:
    f.write(data)
print(f"patched: {expected}")
