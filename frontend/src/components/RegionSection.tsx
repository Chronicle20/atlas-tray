import { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { Installation } from '../../bindings/changeme/config/models';
import { InstallationItem } from './InstallationItem';

interface RegionSectionProps {
  region: string;
  installations: Installation[];
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  launching?: string | null;
}

export function RegionSection({ 
  region, 
  installations, 
  onLaunch, 
  onEdit, 
  onDelete,
  launching
}: RegionSectionProps) {
  const [isExpanded, setIsExpanded] = useState(true);

  const toggleExpanded = () => {
    setIsExpanded(!isExpanded);
  };

  return (
    <div className="bg-card rounded-lg border">
      <button
        onClick={toggleExpanded}
        className="w-full flex items-center justify-between p-4 text-left hover:bg-accent/50 transition-colors rounded-t-lg"
        aria-expanded={isExpanded}
        aria-label={`Toggle ${region} region`}
      >
        <div className="flex items-center gap-3">
          {isExpanded ? (
            <ChevronDown className="w-4 h-4 text-muted-foreground" />
          ) : (
            <ChevronRight className="w-4 h-4 text-muted-foreground" />
          )}
          <h2 className="text-lg font-semibold text-foreground">{region}</h2>
          <span className="text-sm text-muted-foreground">
            ({installations.length} {installations.length === 1 ? 'installation' : 'installations'})
          </span>
        </div>
      </button>

      {isExpanded && (
        <div className="px-4 pb-4">
          {installations.length > 0 ? (
            <div className="space-y-2">
              {installations.map((installation, index) => (
                <InstallationItem
                  key={`${region}-${index}`}
                  installation={installation}
                  region={region}
                  index={index}
                  onLaunch={onLaunch}
                  onEdit={onEdit}
                  onDelete={onDelete}
                  isLaunching={launching === `${region}-${index}`}
                />
              ))}
            </div>
          ) : (
            <div className="text-center py-8">
              <div className="text-muted-foreground">
                <p>No installations in this region.</p>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}