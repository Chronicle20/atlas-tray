import { useState, useEffect } from 'react';
import { Play, Edit3, Trash2, Settings, GripVertical, ImageOff } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Installation } from '../../bindings/github.com/Chronicle20/atlas-tray/config/models';
import { useInstallationIcon } from '@/hooks/useInstallationIcon';
import {
  useSortable
} from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';

interface InstallationItemProps {
  installation: Installation;
  region: string;
  index: number;
  sortableId?: string;
  isDraggable?: boolean;
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  isLaunching?: boolean;
  /** Bumped by App.tsx after any config reload; forces the icon to refetch. */
  iconRefreshToken?: number;
}

export function InstallationItem({
  installation,
  region,
  index,
  sortableId,
  isDraggable = false,
  onLaunch,
  onEdit,
  onDelete,
  isLaunching = false,
  iconRefreshToken = 0
}: InstallationItemProps) {
  const [imageError, setImageError] = useState(false);

  const iconDataURL = useInstallationIcon(
    region,
    index,
    installation.path,
    installation.icon ?? '',
    iconRefreshToken,
  );

  useEffect(() => {
    setImageError(false);
  }, [iconDataURL]);

  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: sortableId || `${region}-${index}`,
    disabled: !isDraggable || isLaunching,
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  };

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
    <div 
      ref={setNodeRef} 
      style={style}
      className={`flex items-center justify-between p-3 bg-background rounded border transition-colors ${
        isDragging ? 'opacity-50 z-10' : 'hover:bg-accent'
      }`}
    >
      {/* Drag handle (only shown when draggable) */}
      {isDraggable && (
        <div 
          {...attributes} 
          {...listeners}
          className="cursor-grab active:cursor-grabbing p-1 text-muted-foreground hover:text-foreground touch-none"
          title="Drag to reorder"
        >
          <GripVertical className="w-4 h-4" />
        </div>
      )}

      <div 
        className="flex items-center gap-3 flex-1 min-w-0 cursor-pointer" 
        onClick={handleLaunch}
        title={`Click to launch ${installation.name}`}
      >
        {/* Installation icon - 32x32 as per specification */}
        <div className="w-8 h-8 bg-primary/10 rounded flex items-center justify-center flex-shrink-0">
          {iconDataURL && !imageError ? (
            <img
              src={iconDataURL}
              alt={`${installation.name} icon`}
              className="w-8 h-8 rounded object-contain"
              onError={handleImageError}
            />
          ) : (
            <ImageOff className="w-4 h-4 text-muted-foreground" />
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

      {/* Always visible. These were previously revealed on hover, which made
          the row's controls appear and disappear as the pointer moved. */}
      <div className="flex items-center gap-2">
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