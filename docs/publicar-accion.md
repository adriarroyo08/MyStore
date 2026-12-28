# Publicar una versión de la acción

La versión inicial `v1.0.0` apunta al commit
`f617a436d755ba46e268023adfc83a8523e4d296` de `master`, y la versión `v1.1.0`
junto con la etiqueta móvil `v1` apuntan a
`f2935484484c7732ff08da085c6e04723d7e06b2`. La versión `v1.1.0` incorpora el
input opcional `channel` (`stable` por defecto; `beta` publica una beta sin
sustituir la estable). Respecto a `v1.0.0`, conserva los nombres y valores por
defecto de todos los inputs existentes y, al omitir `channel`, sigue publicando
en estable; por tanto, es compatible con los usos actuales de `v1`.

Usa semver: correcciones incrementan el parche, funciones compatibles incrementan
la versión menor y cambios incompatibles requieren una versión mayor. No muevas
etiquetas semver ya publicadas. Mueve `v1` solo a versiones compatibles 1.x;
para una versión incompatible crea la serie `v2` y conserva `v1`.

Para publicar, con los cambios revisados e integrados en `master`:

1. Actualiza las referencias y elige el commit que vas a publicar:

   ```bash
   git fetch origin master --tags
   release_commit=$(git rev-parse origin/master)
   release_version=v1.1.1 # sustituye por la nueva versión semver
   ```

2. Ejecuta las comprobaciones de `AGENTS.md` para los ficheros afectados y revisa
   el diff de `action.yml` respecto a la versión anterior. Comprueba que se
   conservan los nombres y valores por defecto de sus inputs y que, sin
   `channel`, se publica en estable. Publica solo si la CI del commit elegido de
   `master` está en verde.

3. Crea la etiqueta semver y mueve la etiqueta mayor compatible:

   ```bash
   git tag "$release_version" "$release_commit"
   git push origin "refs/tags/$release_version"
   git tag -f v1 "$release_commit"
   git push origin refs/tags/v1 --force
   ```

4. Escribe las notas en un fichero `release-notes.md` fuera del repositorio,
   indicando entradas, salidas y cambios respecto a la versión anterior.
   Publica:

   ```bash
   gh release create "$release_version" --repo adriarroyo08/MyStore \
     --verify-tag --title "Acción MyStore $release_version" \
     --notes-file /ruta/al/release-notes.md
   ```

5. Verifica las referencias remotas y la release:

   ```bash
   git ls-remote --tags https://github.com/adriarroyo08/MyStore 'refs/tags/v1' "refs/tags/$release_version"
   gh release view "$release_version" --repo adriarroyo08/MyStore
   ```

   Ambas etiquetas deben apuntar al commit elegido. Actualiza el ejemplo con SHA
   del README si cambia la versión recomendada.
