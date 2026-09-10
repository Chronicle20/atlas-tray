import { useEffect, useState } from 'react';
import { GetInstallationIconDataURL } from '../../bindings/github.com/Chronicle20/atlas-tray/app';

/**
 * Fetches an installation's icon as a data URL.
 *
 * Returns null while loading and on any failure. The failure is swallowed
 * deliberately: a missing icon is not something the user can action, and one
 * toast per row on a fresh profile would be unusable. It is console.warn'd so
 * it stays visible in devtools.
 *
 * Each row owns its own effect, so one failing entry cannot block another.
 *
 * refreshToken is load-bearing. The natural effect key would be
 * [region, index, path, iconPath], and that is wrong: UploadCustomIcon names
 * the file `${name}_icon.png`, so re-uploading a new PNG for an entry whose
 * name is unchanged writes a different file at the same path. iconPath is
 * byte-identical before and after, the effect never refires, and the row keeps
 * showing the old icon until restart. App.tsx bumps the token in loadConfig(),
 * which runs after every add, edit, and delete.
 */
export function useInstallationIcon(
  region: string,
  index: number,
  path: string,
  iconPath: string,
  refreshToken: number,
): string | null {
  const [dataURL, setDataURL] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;

    setDataURL(null);

    GetInstallationIconDataURL(region, index)
      .then((url) => {
        if (!cancelled) {
          setDataURL(url || null);
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setDataURL(null);
          console.warn(`Failed to load icon for ${region}[${index}]:`, err);
        }
      });

    return () => {
      // Without this, a slow response for a previous key can land after a
      // newer one and overwrite it.
      cancelled = true;
    };
  }, [region, index, path, iconPath, refreshToken]);

  return dataURL;
}
