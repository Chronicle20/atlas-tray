import React, { useState } from 'react';
import { InstallationEntry } from '../../types/config';
import EntryList from '../entries/EntryList';

interface RegionSectionProps {
  regionName: string;
  entries: InstallationEntry[];
  onLaunchEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onEditEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onDeleteEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onReorderEntries: (regionName: string, entries: InstallationEntry[]) => void;
}

const RegionSection: React.FC<RegionSectionProps> = ({
  regionName,
  entries,
  onLaunchEntry,
  onEditEntry,
  onDeleteEntry,
  onReorderEntries
}) => {
  const [isExpanded, setIsExpanded] = useState(true);

  return (
    <div className="region-section bg-gray-800 rounded-lg mb-4 overflow-hidden">
      {/* Region Header */}
      <div 
        className="region-header bg-gray-700 p-4 cursor-pointer select-none hover:bg-gray-600 transition-colors"
        onClick={() => setIsExpanded(!isExpanded)}
      >
        <div className="flex items-center justify-between">
          <h3 className="text-lg font-semibold text-white">{regionName}</h3>
          <span className={`text-white transform transition-transform ${isExpanded ? 'rotate-90' : 'rotate-0'}`}>
            ▶
          </span>
        </div>
        <div className="text-sm text-gray-300 mt-1">
          {entries.length} installation{entries.length !== 1 ? 's' : ''}
        </div>
      </div>

      {/* Region Content */}
      {isExpanded && (
        <div className="region-content p-4">
          {entries.length === 0 ? (
            <div className="text-gray-400 text-center py-8">
              No installations in this region
            </div>
          ) : (
            <EntryList
              entries={entries}
              regionName={regionName}
              onLaunchEntry={onLaunchEntry}
              onEditEntry={onEditEntry}
              onDeleteEntry={onDeleteEntry}
              onReorderEntries={onReorderEntries}
            />
          )}
        </div>
      )}
    </div>
  );
};

export default RegionSection;