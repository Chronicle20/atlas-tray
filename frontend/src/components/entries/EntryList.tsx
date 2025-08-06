import React from 'react';
import { InstallationEntry } from '../../types/config';
import EntryItem from './EntryItem';

interface EntryListProps {
  entries: InstallationEntry[];
  regionName: string;
  onLaunchEntry: (entry: InstallationEntry) => void;
  onEditEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onDeleteEntry: (regionName: string, entryIndex: number) => void;
  onReorderEntries: (regionName: string, entries: InstallationEntry[]) => void;
}

const EntryList: React.FC<EntryListProps> = ({
  entries,
  regionName,
  onLaunchEntry,
  onEditEntry,
  onDeleteEntry,
  onReorderEntries
}) => {
  // TODO: Implement drag-and-drop functionality for reordering
  
  return (
    <div className="entry-list space-y-2">
      {entries.map((entry, index) => (
        <EntryItem
          key={`${regionName}-${index}`}
          entry={entry}
          regionName={regionName}
          entryIndex={index}
          onLaunchEntry={onLaunchEntry}
          onEditEntry={onEditEntry}
          onDeleteEntry={onDeleteEntry}
        />
      ))}
    </div>
  );
};

export default EntryList;