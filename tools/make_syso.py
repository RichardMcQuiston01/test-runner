#!/usr/bin/env python3
"""Turn assets/tstest.ico into src/rsrc_windows_amd64.syso so `go build` embeds the icon.

Usage (from the repository root):
    python tools/make_syso.py assets/tstest.ico src/rsrc_windows_amd64.syso
"""
import struct
import sys

RT_ICON = 3
RT_GROUP_ICON = 14
LANG_EN_US = 0x0409
GROUP_ID = 1


def read_ico(path: str) -> list[tuple[bytes, bytes]]:
    """Return (group entry fields, image bytes) for every image in an .ico file."""
    data = open(path, "rb").read()
    reserved, kind, count = struct.unpack_from("<HHH", data, 0)
    if reserved != 0 or kind != 1:
        raise ValueError(f"{path} is not a valid .ico file")
    images = []
    for index in range(count):
        width, height, colors, res, planes, bits, size, offset = struct.unpack_from(
            "<BBBBHHII", data, 6 + 16 * index
        )
        images.append((struct.pack("<BBBBHHI", width, height, colors, res, planes, bits, size), data[offset : offset + size]))
    return images


def build_syso(images: list[tuple[bytes, bytes]]) -> bytes:
    count = len(images)
    group = struct.pack("<HHH", 0, 1, count)
    for index, (fields, _) in enumerate(images):
        group += fields + struct.pack("<H", index + 1)

    # Layout: root dir, two type dirs, name dirs, language dirs, data entries, blobs.
    blobs = [data for _, data in images] + [group]
    icon_ids = list(range(1, count + 1))

    offsets = {}
    cursor = 16 + 2 * 8
    offsets["icon_type_dir"] = cursor
    cursor += 16 + count * 8
    offsets["group_type_dir"] = cursor
    cursor += 16 + 8
    offsets["icon_name_dirs"] = []
    for _ in icon_ids:
        offsets["icon_name_dirs"].append(cursor)
        cursor += 16 + 8
    offsets["group_name_dir"] = cursor
    cursor += 16 + 8
    offsets["data_entries"] = []
    for _ in blobs:
        offsets["data_entries"].append(cursor)
        cursor += 16
    blob_offsets = []
    for blob in blobs:
        blob_offsets.append(cursor)
        cursor += (len(blob) + 3) & ~3
    total = cursor

    section = bytearray(total)

    def directory(at: int, entries: list[tuple[int, int]]) -> None:
        struct.pack_into("<IIHHHH", section, at, 0, 0, 0, 0, 0, len(entries))
        for index, (identifier, target) in enumerate(entries):
            struct.pack_into("<II", section, at + 16 + 8 * index, identifier, target)

    subdir = 0x80000000
    directory(0, [(RT_ICON, subdir | offsets["icon_type_dir"]), (RT_GROUP_ICON, subdir | offsets["group_type_dir"])])
    directory(offsets["icon_type_dir"], [(icon_id, subdir | offsets["icon_name_dirs"][i]) for i, icon_id in enumerate(icon_ids)])
    directory(offsets["group_type_dir"], [(GROUP_ID, subdir | offsets["group_name_dir"])])
    for index in range(count):
        directory(offsets["icon_name_dirs"][index], [(LANG_EN_US, offsets["data_entries"][index])])
    directory(offsets["group_name_dir"], [(LANG_EN_US, offsets["data_entries"][count])])

    relocations = []
    for index, blob in enumerate(blobs):
        entry = offsets["data_entries"][index]
        struct.pack_into("<IIII", section, entry, blob_offsets[index], len(blob), 0, 0)
        section[blob_offsets[index] : blob_offsets[index] + len(blob)] = blob
        relocations.append(entry)  # RVA field is patched by the linker (ADDR32NB)

    header_size = 20 + 40
    reloc_offset = header_size + len(section)
    symbol_offset = reloc_offset + 10 * len(relocations)
    out = struct.pack("<HHIIIHH", 0x8664, 1, 0, symbol_offset, 1, 0, 0)
    out += struct.pack(
        "<8sIIIIIIHHI", b".rsrc", 0, 0, len(section), header_size, reloc_offset, 0, len(relocations), 0, 0xC0000040
    )
    out += bytes(section)
    for entry in relocations:
        out += struct.pack("<IIH", entry, 0, 3)  # IMAGE_REL_AMD64_ADDR32NB against symbol 0
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)  # section symbol, static
    out += struct.pack("<I", 4)  # empty string table
    return out


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    open(sys.argv[2], "wb").write(build_syso(read_ico(sys.argv[1])))
    print(f"wrote {sys.argv[2]}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
