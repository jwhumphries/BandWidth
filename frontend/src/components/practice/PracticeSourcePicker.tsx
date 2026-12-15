import {useState} from 'react';
import {useBandFolders} from '../../api/bandfolders';
import {useBands} from '../../api/bands';
import {useFolders} from '../../api/folders';
import type {BandSummary} from '../../api/types';

function BandOptgroup({band, enabled}: {band: BandSummary; enabled: boolean}) {
  const {data: folders = []} = useBandFolders(band.id, enabled);
  return (
    <optgroup label={band.name}>
      <option value={`band:${band.id}`}>All {band.name} songs</option>
      {folders.map(f => (
        <option key={f.id} value={`bandfolder:${band.id}:${f.id}`}>
          {f.name}
        </option>
      ))}
    </optgroup>
  );
}

export function PracticeSourcePicker({
  id,
  value,
  onChange,
}: {
  id?: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const [opened, setOpened] = useState(false);
  const {data: folders = []} = useFolders();
  const {data: bands = []} = useBands();
  return (
    <select
      id={id}
      className="select"
      aria-label="Source"
      value={value}
      onFocus={() => setOpened(true)}
      onChange={e => onChange(e.target.value)}
    >
      <option value="all">All Songs</option>
      {folders.length > 0 && (
        <optgroup label="Folders">
          {folders.map(f => (
            <option key={f.id} value={`folder:${f.id}`}>
              {f.name}
            </option>
          ))}
        </optgroup>
      )}
      {bands.map(band => (
        <BandOptgroup
          key={band.id}
          band={band}
          enabled={opened || value.startsWith(`bandfolder:${band.id}:`)}
        />
      ))}
    </select>
  );
}
