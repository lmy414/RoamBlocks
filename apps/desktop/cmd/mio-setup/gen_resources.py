"""Regenerate the checked-in amd64 COFF object from Mio's ICO and manifest."""
from pathlib import Path
from struct import pack, pack_into, unpack_from

HERE = Path(__file__).resolve().parent
ico = (HERE / '../../assets/mio-app-icon.ico').read_bytes()
header = ico[:6]
_, _, count = unpack_from('<3H', header)
group = bytearray(header)
images = {}
for i in range(count):
    at = 6 + 16 * i
    size, offset = unpack_from('<2I', ico, at + 8)
    images[i + 1] = ico[offset:offset + size]
    group.extend(ico[at:at + 12] + pack('<H', i + 1))
resources = {3: images, 14: {1: group}, 24: {1: (HERE / 'mio.manifest').read_bytes()}}

# IMAGE_RESOURCE_DIRECTORY tree: type, resource ID and neutral language.
def directory_size(n):
    return 16 + 8 * n

root_size = directory_size(len(resources))
next_dir = root_size
entries_at = root_size + sum(directory_size(len(ids)) + len(ids) * 24 for ids in resources.values())
entry = entries_at
raw = bytearray(entries_at + 16 * sum(map(len, resources.values())))
relocations = []
pack_into('<H', raw, 14, len(resources))
for i, (typ, ids) in enumerate(resources.items()):
    pack_into('<2I', raw, 16 + 8 * i, typ, next_dir | 0x80000000)
    type_dir = next_dir
    next_dir += directory_size(len(ids))
    pack_into('<H', raw, type_dir + 14, len(ids))
    for j, (name, data) in enumerate(ids.items()):
        pack_into('<2I', raw, type_dir + 16 + 8 * j, name, next_dir | 0x80000000)
        pack_into('<H2I', raw, next_dir + 14, 1, 0, entry)
        next_dir += 24
        raw.extend(bytes((-len(raw)) % 8))
        pack_into('<2I', raw, entry, len(raw), len(data))
        relocations.append(pack('<2IH', entry, 0, 3))  # ADDR32NB
        raw.extend(data)
        entry += 16

raw.extend(bytes((-len(raw)) % 4))
reloc_at = 60 + len(raw)
header = pack('<2H3I2H', 0x8664, 1, 0, reloc_at + 10 * len(relocations), 1, 0, 0)
section = pack('<8s6I2HI', b'.rsrc', 0, 0, len(raw), 60, reloc_at, 0, len(relocations), 0, 0x40000040)
symbols = pack('<8sIhHBBI', b'.rsrc', 0, 1, 0, 3, 0, 4)
(HERE / 'rsrc_windows_amd64.syso').write_bytes(header + section + raw + b''.join(relocations) + symbols)
