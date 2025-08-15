import { useState } from 'react';
import { Play, Edit3, Trash2, Settings } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Installation } from '../../bindings/changeme/config/models';

interface InstallationItemProps {
  installation: Installation;
  region: string;
  index: number;
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  isLaunching?: boolean;
}

export function InstallationItem({
  installation,
  region,
  index,
  onLaunch,
  onEdit,
  onDelete,
  isLaunching = false
}: InstallationItemProps) {
  const [imageError, setImageError] = useState(false);

  const handleLaunch = () => {
    onLaunch(region, index);
  };

  const handleEdit = () => {
    if (onEdit) {
      onEdit(region, index);
    }
  };

  const handleDelete = () => {
    if (onDelete) {
      onDelete(region, index);
    }
  };

  const handleImageError = () => {
    setImageError(true);
  };

  return (
    <div className="group flex items-center justify-between p-3 bg-background rounded border hover:bg-accent transition-colors">
      <div 
        className="flex items-center gap-3 flex-1 min-w-0 cursor-pointer" 
        onClick={handleLaunch}
        title={`Click to launch ${installation.name}`}
      >
        {/* Installation icon - 32x32 as per specification */}
        <div className="w-8 h-8 bg-primary/10 rounded flex items-center justify-center flex-shrink-0">
          {installation.icon && !imageError ? (
            <img 
              src={installation.icon} 
              alt={`${installation.name} icon`}
              className="w-8 h-8 rounded object-cover"
              onError={handleImageError}
            />
          ) : (
            <span className="text-xs font-mono text-primary font-semibold">MS</span>
          )}
        </div>

        <div className="flex-1 min-w-0">
          <div className="font-medium text-foreground truncate">
            {installation.name}
          </div>
          <div className="text-xs text-muted-foreground font-mono truncate">
            {installation.path}
          </div>
          {installation.args && (
            <div className="text-xs text-muted-foreground mt-1 flex items-center gap-1">
              <Settings className="w-3 h-3" />
              <span className="truncate">{installation.args}</span>
            </div>
          )}
        </div>
      </div>

      <div className="flex items-center gap-2 opacity-100 group-hover:opacity-100 md:opacity-0 transition-opacity">
        {onEdit && (
          <Button 
            variant="ghost" 
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              handleEdit();
            }}
            className="h-8 w-8 p-0"
            title="Edit installation"
          >
            <Edit3 className="w-4 h-4" />
          </Button>
        )}
        
        {onDelete && (
          <Button 
            variant="ghost" 
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              handleDelete();
            }}
            className="h-8 w-8 p-0 text-destructive hover:text-destructive"
            title="Delete installation"
          >
            <Trash2 className="w-4 h-4" />
          </Button>
        )}
        
        <Button 
          onClick={(e) => {
            e.stopPropagation();
            handleLaunch();
          }} 
          size="sm"
          disabled={isLaunching}
          className="flex items-center gap-2"
        >
          <Play className={`w-4 h-4 ${isLaunching ? 'animate-spin' : ''}`} />
          {isLaunching ? 'Launching...' : 'Launch'}
        </Button>
      </div>
    </div>
  );
}