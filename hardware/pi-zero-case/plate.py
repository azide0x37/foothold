# /// script
# requires-python = ">=3.12,<3.13"
# dependencies = ["cadquery==2.6.1", "trimesh==5.2.5", "shapely==2.1.2", "svgelements==1.9.6"]
# ///
"""Build the fitted pair for a single A1 mini plate and the two plain shells."""
import argparse
from pathlib import Path
import tempfile

import bambu
import case
import replacement_base


def panels():
    """Keep the raised strokes on the bed, with a 0.40 mm recess around them."""
    top = case.roundbox(70, 14, 5, case.H-case.INK, case.H).val()
    bottom = [case.roundbox(12, 11.6, 3, 0, case.INK).val().translate((x, 0, 0))
              for x in (-36.3, 36.3)]
    bolt = case.roundbox(17, 13, 3, 0, case.INK).val().translate((case.PWR, 30, 0))
    return {"Lid": [top.translate((0, case.LOGO_Y, 0))], "Base": bottom + [bolt]}


def embossed(shell, pockets, marks):
    background = case.remove(shell, pockets)
    result = case.unite(background, marks)
    expected = shell.Volume() - sum(p.Volume() for p in pockets) + sum(m.Volume() for m in marks)
    if abs(result.Volume()-expected) > 0.001 or len(result.Solids()) != 1 or not result.isValid():
        raise ValueError("Raised design must be entirely within the recess and attached")
    return result


def mono_plate(parts, dest):
    # Rotate both halves together so the 82 mm depths fit across the 180 mm bed.
    placed = [case.plate(parts[name], name).rotate((0, 0, 0), (0, 0, 1), 90)
              .translate((offset, 0, 0)) for name, offset in [("Base", -44), ("Lid", 44)]]
    pair = case.cq.Compound.makeCompound(placed)
    # Retain the same linear tolerance while keeping the two-shell STL under 2 MiB.
    pair.copy(mesh=False).exportStl(str(dest), tolerance=0.018, angularTolerance=0.17, relative=False)
    mesh = case.trimesh.load_mesh(dest)
    if len(pair.Solids()) != 2 or dest.stat().st_size > 2 << 20:
        raise ValueError("Expected two shells under 2 MiB")
    left = mesh.triangles_center[:, 0] < 0
    pieces = [mesh.submesh([mask], append=True, repair=False) for mask in (left, ~left)]
    for solid, part in zip(placed, pieces):
        if not part.is_volume or abs(part.bounds[0, 2]) > 1e-4:
            raise ValueError("Unprintable embossed shell")
        if abs(part.volume-solid.Volume()) > 0.003*solid.Volume():
            raise ValueError("Unexpected embossed mesh volume")
    if abs(pieces[1].bounds[0, 0]-pieces[0].bounds[1, 0]-6) > 0.001:
        raise ValueError("Check the gap between shells")
    print(f"{dest.name}  {len(mesh.faces)} triangles  {mesh.extents} mm")


def project(folder, shells, art, paths):
    with tempfile.TemporaryDirectory(prefix="foothold-pair-") as scratch:
        wd = Path(scratch)
        models = wd / "models"
        models.mkdir()
        for name, shell in shells.items():
            pieces = [m for group in art[name].values() for m in group]
            body = case.remove(shell, pieces)
            if abs(body.Volume()+sum(m.Volume() for m in pieces)-shell.Volume()) > 0.001:
                raise ValueError(f"Inlay mismatch on {name}")
            case.export(body, name, models)
            for label, shapes in art[name].items():
                case.export(case.cq.Compound.makeCompound(shapes), label, models, False)
        params = ("0.4", 3, "smooth")
        file = bambu.create(paths, wd, *params, replacement="Pair", folder=wd)
        bambu.inspect_3mf(file, *params, replacement="Pair")
        sec, grams, swaps = bambu.slice_test(paths[0], wd, file, *params, replacement="Pair")
        out = folder / "Foothold-Trio-A1-mini-0.4.3mf"
        out.write_bytes(file.read_bytes())
        print(f"{out.name}  {sec}s  {grams:.2f}g  {swaps} changes")


def build(folder, paths):
    folder.mkdir(parents=True, exist_ok=True)
    base = replacement_base.tray(side=2, depth=1)
    lid = case.cap(side_ticks=1, depth_ticks=2)
    case.check_fit(base, lid, 2.05)
    replacement_base.check_travel(base, lid, side=2, depth=1)
    shells = {"Base": base, "Lid": lid}
    art = {"Base": case.underside(), "Lid": case.logo()}
    relief = {}
    for key, pockets in panels().items():
        marks = [m for group in art[key].values() for m in group]
        relief[key] = embossed(shells[key], pockets, marks)
    mono_plate(relief, folder / "Foothold-Embossed.stl")
    case.export(base, "Foothold-Plain-Bottom", folder)
    case.export(case.plate(lid, "Lid"), "Foothold-Plain-Top", folder)
    if paths:
        project(folder, shells, art, paths)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--stl-only", action="store_true", help="Skip the Bambu Studio project")
    parser.add_argument("--app", type=Path, default=bambu.DEFAULT / "MacOS/BambuStudio")
    parser.add_argument("--profiles", type=Path, default=bambu.DEFAULT / "Resources/profiles/BBL")
    args = parser.parse_args()
    build(args.out.resolve(), None if args.stl_only else (args.app.resolve(), args.profiles.resolve()))
