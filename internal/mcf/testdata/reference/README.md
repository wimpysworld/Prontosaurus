# TSU9200 reference example

The files in the parent directory are test data for a TSU9200 project (MCF), which is a SQLite 3 database:

- `mcf-example.mcf`: a project with two activities, two devices and two favourites.
- `mcf-example.expected.txt`: its content, in the order of the sequence columns.
- `other-schema.db`: a SQLite database that is not a project.

`build.py` writes the three files. The expected text comes from the description in the script, and never from the Go reader. The script needs only the Python standard library:

```
python3 -I build.py ..
```

The committed files are the reference, because another SQLite version can write other bytes.

We invented all names, codes and images. The names of the tables and columns follow the template file of Pronto Configurator 1.0.26. That file belongs to the vendor, so it is not in this repository. The example leaves out the columns that Prontosaurus does not read.

No project that the vendor program saved was available. So no real file confirms this form.
