# Mockups

The scripts the mockups of the app were made from, kept so they can be
made again. They are not part of the app or the build.

- `gen.py` writes the artboards, Today in a wide and a narrow window and
  Sources, in light and dark, from one set of tokens.
- `motion.py` writes the artboard of the controls and motion. Run it after
  `gen.py`, whose tokens it imports.

Both write into a folder `project/` beside them, which is not kept in
git:

```
cd docs/mockups
mkdir -p project
python3 gen.py
python3 motion.py
```

The headlines, handles and numbers in them are invented examples.
