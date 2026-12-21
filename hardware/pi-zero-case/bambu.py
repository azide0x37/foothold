"""Package stock A1 mini presets and the generated meshes with Bambu Studio.

Run with UV. Requires Bambu Studio 2.9, no account and no printer connection.
All work takes place inside a temporary Bambu data directory.
"""
import argparse
import json
from pathlib import Path
import struct
import subprocess
import tempfile
import xml.etree.ElementTree as ET
from zipfile import ZipFile, ZIP_DEFLATED

HERE = Path(__file__).resolve().parent / "silk-v2"
COLORS = ["#009F70", "#FAF6EE", "#DAE733", "#222326"]
DEFAULT = Path("/Applications/BambuStudio.app/Contents")
NAMES = {1: "Foothold Grip 2 - tray and face down lid"}
# Studio's saved name for the Smooth PEI / High Temp option.
PLATES = {"textured": "Textured PEI Plate", "smooth": "High Temp Plate"}


def resolved(directory, name):
    # CLI --load-settings needs the full profile, including Bambu's own
    # referenced printer templates. Child overrides take priority.
    leaf = json.loads((directory / (name + ".json")).read_text())
    cfg = resolved(directory, leaf["inherits"]) if "inherits" in leaf else {}
    for include in leaf.get("include", []):
        cfg.update(resolved(directory, include))
    cfg.update(leaf)
    for field in ("inherits", "include"):
        cfg.pop(field, None)
    return cfg


def invoke(app, wd, args):
    data = wd / "data"
    data.mkdir(exist_ok=True)
    proc = subprocess.run([str(app), "--datadir", str(data), "--debug", "2",
                           "--outputdir", str(wd), *args], cwd=wd,
                          capture_output=True, text=True)
    if proc.returncode:
        raise RuntimeError((proc.stdout + proc.stderr)[-2200:])


def shells(replacement):
    return (replacement,) if replacement in ("Base", "Lid") else ("Base", "Lid")


def preset(paths, wd, nozzle, ncolors, plate, *, replacement=None, folder=HERE):
    if replacement not in (None, "Base", "Lid", "Pair") or (replacement and ncolors != 3):
        raise ValueError("Black replacement parts and pairs use three colors")
    colors = [COLORS[3], COLORS[1], COLORS[2]] if replacement else COLORS[:ncolors]
    app, root = paths
    fine = nozzle == "0.2"
    suffix = " 0.2 nozzle" if fine else ""
    def emit(kind, name, updates=None):
        cfg = resolved(root / kind, name)
        cfg.update(updates or {})
        p = wd / (name + ".json")
        p.write_text(json.dumps(cfg))
        return str(p)
    machine = emit("machine", f"Bambu Lab A1 mini {nozzle} nozzle")
    process = emit("process", ("0.10" if fine else "0.20")+"mm Standard @BBL A1M"+suffix, {
        "wall_loops": "6" if fine else "4",
        "bottom_shell_layers": "8" if fine else "5",
        "top_shell_layers": "8" if fine else "5",
        "sparse_infill_density": "20%", "sparse_infill_pattern": "gyroid",
        "outer_wall_speed": "40", "enable_support": "0", "brim_type": "no_brim",
        "enable_prime_tower": "1" if ncolors > 1 else "0", "prime_tower_width": "32",
    })
    filaments = []
    for i in range(1, ncolors + 1):
        # Bambu doesn't ship a Generic Silk preset for 0.2. Use its A1M
        # Generic PLA baseline at that diameter, including its 1.6 mm³/s cap.
        silk = i == 2 or (i == 1 and not replacement)
        kind = "Generic PLA Silk" if not fine and silk else "Generic PLA"
        name = kind+" @BBL A1M"+suffix
        settings = resolved(root / "filament", name)
        settings["filament_colour"] = [colors[i-1]]
        p = wd / f"filament-{i}.json"
        p.write_text(json.dumps(settings))
        filaments.append(str(p))
    invoke(app, wd, ["--load-settings", machine+";"+process, "--load-filaments",
                     ";".join(filaments), "--export-3mf", "template.3mf",
                     str(folder / "models" / (shells(replacement)[0] + ".stl"))])
    with ZipFile(wd / "template.3mf") as z:
        settings = json.loads(z.read("Metadata/project_settings.config"))
    settings["filament_colour"] = colors
    settings["extruder_nozzle_diameter"] = [nozzle]
    settings["filament_map"] = ["1"] * len(filaments)
    settings["filament_map_2"] = ["1"] * len(filaments)
    settings["curr_bed_type"] = PLATES[plate]
    settings["enable_prime_tower"] = "1" if ncolors > 1 else "0"
    settings["wipe_tower_x"] = ["74" if len(shells(replacement)) == 1 else "16"]
    settings["wipe_tower_y"] = ["130" if len(shells(replacement)) == 1 else "118"]
    if ncolors > 1:
        flush = [[0, 560, 365, 180], [265, 0, 260, 165],
                 [305, 405, 0, 165], [435, 650, 515, 0]]
        if replacement:
            # Remap the black, white and lime entries of the four-colour matrix.
            flush = [[flush[i][j] for j in (3, 1, 2)] for i in (3, 1, 2)]
        settings["flush_volumes_matrix"] = [
            str(v) for row in flush[:ncolors] for v in row[:ncolors]]
        settings["flush_volumes_vector"] = ["140"] * (2*ncolors)
    overrides = ("wall_loops;bottom_shell_layers;top_shell_layers;sparse_infill_density;"
                 "sparse_infill_pattern;outer_wall_speed;enable_support;brim_type;"
                 "enable_prime_tower;prime_tower_width")
    settings["different_settings_to_system"][0] = overrides
    assert settings["nozzle_diameter"] == [nozzle]
    assert settings["printer_model"] == "Bambu Lab A1 mini"
    assert float(settings["layer_height"]) == float(nozzle)/2
    assert len(settings["machine_start_gcode"]) > 1000
    assert len(settings["filament_settings_id"]) == len(filaments)
    return settings


def read_mesh(name, folder=HERE):
    blob = (folder / "models" / (name+".stl")).read_bytes()
    idx, faces = {}, []
    for record in struct.iter_unpack("<12x9f2x", blob[84:]):
        face = [idx.setdefault(record[i:i+3], len(idx)) for i in (0, 3, 6)]
        assert len(set(face)) == 3
        faces.append(face)
    return idx, faces


def add_mesh(root, num, name, folder=HERE):
    points, faces = read_mesh(name, folder)
    obj = ET.SubElement(root, "object", id=str(num), type="model")
    mesh = ET.SubElement(obj, "mesh")
    vertices = ET.SubElement(mesh, "vertices")
    for x, y, z in points:
        ET.SubElement(vertices, "vertex", x=f"{x:.9g}", y=f"{y:.9g}", z=f"{z:.9g}")
    triangles = ET.SubElement(mesh, "triangles")
    for a, b, c in faces:
        ET.SubElement(triangles, "triangle", v1=str(a), v2=str(b), v3=str(c))
    return len(faces)


def meta(node, key, value):
    ET.SubElement(node, "metadata", key=str(key), value=str(value))


def project(wd, ncolors, profile, *, replacement=None, folder=HERE):
    model = ET.Element("model", unit="millimeter",
                       xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02")
    model.set("xmlns:BambuStudio", "http://schemas.bambulab.com/package/2021")
    for name, val in [("Application", "BambuStudio-02.09.02.65"),
                      ("BambuStudio:3mfVersion", "1"), ("Designer", "Foothold"),
                      ("Title", "Foothold - Pi Zero W / 2 W")]:
        ET.SubElement(model, "metadata", name=name).text = val
    res = ET.SubElement(model, "resources")
    build = ET.SubElement(model, "build")
    config = ET.Element("config")
    placements = []
    def pieces_for(name):
        parts = [(name, 1)]
        if ncolors > 1:
            parts.extend([(name+"-white", 2), (name+"-lime", 3)])
            if name == "Base":
                # Use white for the inner chevrons and rails on the trio.
                parts.append(("Base-black", 4 if ncolors == 4 else 2))
        return parts

    # The shell depths fit across X. Reserve the back for the prime tower.
    y = 62 if ncolors > 1 else 90
    pieces = [(1, 46, y, "Base - clips up", pieces_for("Base")),
              (1, 134, y, "Lid - grille down", pieces_for("Lid"))]
    if len(shells(replacement)) == 1:
        label = "Base - black clips up" if replacement == "Base" else "Lid - black face down"
        pieces = [(1, 90, 68, label, pieces_for(replacement))]
    num = 0
    for plate, x, y, label, parts in pieces:
        ids = []
        for name, material in parts:
            num += 1
            count = add_mesh(res, num, name, folder)
            ids.append((num, name, material, count))
        num += 1
        obj = ET.SubElement(res, "object", id=str(num), type="model")
        components = ET.SubElement(obj, "components")
        cfg = ET.SubElement(config, "object", id=str(num))
        meta(cfg, "name", label)
        meta(cfg, "extruder", parts[0][1])
        for objid, name, material, count in ids:
            ET.SubElement(components, "component", objectid=str(objid))
            part = ET.SubElement(cfg, "part", id=str(objid), subtype="normal_part")
            if replacement == "Pair" and name == "Base-black":
                name = "Base-white-rails"
            meta(part, "name", name)
            meta(part, "extruder", material)
            ET.SubElement(part, "mesh_stat", face_count=str(count), edges_fixed="0",
                          degenerate_facets="0", facets_removed="0", facets_reversed="0",
                          backwards_edges="0")
        transform = f"0 1 0 -1 0 0 0 0 1 {x} {y} 0"
        ET.SubElement(build, "item", objectid=str(num), transform=transform, printable="1")
        placements.append((plate, num))
    for p, title in NAMES.items():
        plate = ET.SubElement(config, "plate")
        meta(plate, "plater_id", p)
        meta(plate, "plater_name", f"Foothold black {replacement.lower()}" if replacement else title)
        meta(plate, "locked", "false")
        # The desktop app may restore its last global plate when opening a project.
        meta(plate, "bed_type", profile["curr_bed_type"])
        for group, i in placements:
            if p == group:
                placement = ET.SubElement(plate, "model_instance")
                meta(placement, "object_id", i)
                meta(placement, "instance_id", 0)
                meta(placement, "identify_id", i)
    with ZipFile(wd / "source.3mf", "w", ZIP_DEFLATED) as z:
        z.writestr("[Content_Types].xml",
                   '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                   '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
                   '<Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>'
                   '<Default Extension="config" ContentType="application/xml"/></Types>')
        z.writestr("_rels/.rels",
                   '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                   '<Relationship Target="/3D/3dmodel.model" Id="rel-1" '
                   'Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>')
        z.writestr("3D/3dmodel.model", ET.tostring(model, encoding="utf-8", xml_declaration=True))
        z.writestr("Metadata/model_settings.config", ET.tostring(config, encoding="utf-8", xml_declaration=True))
        z.writestr("Metadata/project_settings.config", json.dumps(profile))


def create(paths, wd, nozzle, ncolors, plate, *, replacement=None, folder=HERE):
    settings = preset(paths, wd, nozzle, ncolors, plate, replacement=replacement, folder=folder)
    project(wd, ncolors, settings, replacement=replacement, folder=folder)
    invoke(paths[0], wd, ["--orient", "0", "--arrange", "0", "--export-3mf",
                          "project.3mf", str(wd / "source.3mf")])
    return wd / "project.3mf"


def inspect_3mf(file, nozzle, ncolors, plate, *, replacement=None):
    with ZipFile(file) as z:
        assert z.testzip() is None
        assert not any(n.endswith(".gcode") for n in z.namelist())
        cfg = json.loads(z.read("Metadata/project_settings.config"))
        assert cfg["curr_bed_type"] == PLATES[plate]
        assert cfg["printer_model"] == "Bambu Lab A1 mini"
        assert cfg["printer_variant"] == nozzle and cfg["nozzle_diameter"] == [nozzle]
        assert float(cfg["initial_layer_print_height"]) == float(nozzle)/2
        colors = [COLORS[3], COLORS[1], COLORS[2]] if replacement else COLORS[:ncolors]
        assert cfg["filament_colour"] == colors
        for i, profile in enumerate(cfg["filament_settings_id"]):
            uses_silk = i == 1 or (i == 0 and not replacement)
            assert ("Silk" in profile) == (nozzle == "0.4" and uses_silk)
        assert cfg["enable_support"] == "0"
        assert cfg["wall_loops"] == ("6" if nozzle == "0.2" else "4")
        placements = ET.fromstring(z.read("Metadata/model_settings.config"))
        assert len(placements.findall("plate")) == 1
        assert placements.find('plate/metadata[@key="bed_type"]').get("value") == PLATES[plate]
        expected_shells = shells(replacement)
        assert len(placements.findall("plate/model_instance")) == len(expected_shells)
        assert len(placements.findall("object")) == len(expected_shells)
        for name, obj in zip(expected_shells, placements.findall("object")):
            if ncolors > 1:
                expected = ["1", "2", "3"]
                if name == "Base":
                    expected.append("4" if ncolors == 4 else "2")
                assert [p.attrib["value"] for p in
                        obj.findall('part/metadata[@key="extruder"]')] == expected
            else:
                assert len(obj.findall("part")) == 1
            for stat in obj.findall("part/mesh_stat"):
                assert all(v == "0" for k, v in stat.attrib.items() if k != "face_count")
        for attr in ("Metadata/project_settings.config", "Metadata/model_settings.config"):
            data = z.read(attr)
            assert not any(tag in data for tag in [b"/Users/", b"/private/", b"/Volumes/"])


def slice_test(app, wd, path, nozzle, ncolors, bed, *, replacement=None):
    invoke(app, wd, ["--orient", "0", "--arrange", "0", "--slice", "0",
                     "--export-3mf", "proof.3mf", str(path)])
    report = json.loads((wd / "result.json").read_text())
    assert report["return_code"] == 0 and len(report["sliced_plates"]) == 1
    plate = report["sliced_plates"][0]
    count = len(shells(replacement))
    assert len(plate["objects"]) == count
    with ZipFile(wd / "proof.3mf") as proof:
        gcode = proof.read("Metadata/plate_1.gcode")
        assert ("; curr_bed_type = " + PLATES[bed]).encode() in gcode
        root = ET.fromstring(proof.read("Metadata/slice_info.config"))
        counts = {v.get("key"): v.get("value") for v in root.findall("plate/metadata")}
        assert counts["outside"] == counts["support_used"] == "false"
        assert counts["nozzle_diameters"] == nozzle
        ids = [p.get("id") for p in root.findall("plate/filament")]
        assert sorted(ids) == [str(i+1) for i in range(ncolors)]
        boxes = json.loads(proof.read("Metadata/plate_1.json"))["bbox_objects"]
        assert len(boxes) == count + int(ncolors > 1)
        for i, a in enumerate(boxes):
            x, y, X, Y = a["bbox"]
            assert 0 < x < X < 180 and 0 < y < Y < 180
            for b in boxes[i+1:]:
                u, v, U, V = b["bbox"]
                assert X < u or U < x or Y < v or V < y
        if ncolors > 1:
            assert any(b["name"] == "wipe_tower" for b in boxes)
        assert not [w.attrib for w in root.findall("plate/warning")
                    if w.get("msg") != "not_support_traditional_timelapse"]
        return (int(counts["prediction"]), float(counts["weight"]),
                plate["filament_change_times"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", type=Path, default=DEFAULT / "MacOS/BambuStudio")
    parser.add_argument("--profiles", type=Path, default=DEFAULT / "Resources/profiles/BBL")
    parser.add_argument("--plate", choices=PLATES, help="Build only this plate type")
    parser.add_argument("--out", type=Path, default=HERE / "prints")
    args = parser.parse_args()
    args.out.mkdir(exist_ok=True, parents=True)
    paths = args.app.resolve(), args.profiles.resolve()
    for plate in ([args.plate] if args.plate else PLATES):
        for nozzle in ["0.2", "0.4"]:
            for ncolors, label in [(3, "Trio"), (4, "AMS"), (1, "Mono")]:
                out = args.out / f"Foothold-Grip2-{plate.title()}-{label}-{nozzle}.3mf"
                with tempfile.TemporaryDirectory(prefix="foothold-slice-") as tmp:
                    wd = Path(tmp)
                    file = create(paths, wd, nozzle, ncolors, plate)
                    inspect_3mf(file, nozzle, ncolors, plate)
                    stats = slice_test(paths[0], wd, file, nozzle, ncolors, plate)
                    sec, grams, swaps = stats
                    out.write_bytes(file.read_bytes())
                    print(f"{out.name}  {sec}s  {grams:.2f}g  {swaps} changes", flush=True)
