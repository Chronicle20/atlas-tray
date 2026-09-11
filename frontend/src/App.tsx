import { useState, useEffect } from 'react'
import { Button } from "@/components/ui/button";
import { Events, Window } from "@wailsio/runtime";
import { Plus, RefreshCw, ShieldAlert } from "lucide-react";
import { GetConfig, IsElevated, LaunchInstallation, RestartAsAdministrator, ReorderInstallationsInRegion, RenameRegion, UpdateWindowState, UpdateWindowVisibility } from '../bindings/github.com/Chronicle20/atlas-tray/app';
import { Config, Installation } from '../bindings/github.com/Chronicle20/atlas-tray/config/models';
import { RegionSection } from './components/RegionSection';
import { AddEntryDialog } from './components/AddEntryDialog';
import { EditEntryDialog } from './components/EditEntryDialog';
import { DeleteEntryDialog } from './components/DeleteEntryDialog';
import { ThemeToggle } from './components/ThemeToggle';
import { Toaster } from "@/components/ui/toaster";
import { useToast } from "@/hooks/use-toast";

function App() {
  const [config, setConfig] = useState<Config>({});
  const [loading, setLoading] = useState(true);
  const [launching, setLaunching] = useState<string | null>(null);
  // Whether atlas-tray itself is running elevated. A process's elevation cannot
  // change while it runs, so this is read once at startup.
  const [isElevated, setIsElevated] = useState(true);
  const [restartingAsAdmin, setRestartingAsAdmin] = useState(false);
  const { toast } = useToast();

  // Bumped on every config reload so each row refetches its icon. Necessary
  // because UploadCustomIcon writes `${name}_icon.png`: re-uploading for an
  // unchanged name produces an identical icon path, so nothing in the
  // installation object changes even though the file on disk did.
  const [iconRefreshToken, setIconRefreshToken] = useState(0);
  
  // Dialog states
  const [addDialogOpen, setAddDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  
  // Edit/Delete dialog data
  const [editDialogData, setEditDialogData] = useState<{
    region: string;
    installationIndex: number;
    installation: Installation;
  } | null>(null);

  // Minimize-to-tray is handled in Go, by a hook on Common.WindowClosing
  // registered in main.go. It cannot be done from here: a frontend listener is
  // dispatched in parallel with Wails' own window-destroy listener, so by the
  // time HandleWindowClose resolves the window is already gone.

  useEffect(() => {
    // Handle window visibility changes to track window state
    const unregisterShow = Events.On("common:WindowDidShow", async () => {
      try {
        console.log('Window shown - updating visibility state');
        await UpdateWindowVisibility(true);
      } catch (error) {
        console.error('Error updating window visibility state (show):', error);
      }
    });

    const unregisterHide = Events.On("common:WindowDidHide", async () => {
      try {
        console.log('Window hidden - updating visibility state');
        await UpdateWindowVisibility(false);
      } catch (error) {
        console.error('Error updating window visibility state (hide):', error);
      }
    });

    return () => {
      unregisterShow();
      unregisterHide();
    };
  }, []);

  useEffect(() => {
    // Handle window position and size changes to persist window state
    let moveTimeout: ReturnType<typeof setTimeout>;
    let resizeTimeout: ReturnType<typeof setTimeout>;

    const saveWindowState = async () => {
      try {
        const position = await Window.Position();
        const size = await Window.Size();
        
        console.log(`Saving window state: x=${position.x}, y=${position.y}, width=${size.width}, height=${size.height}`);
        await UpdateWindowState(position.x, position.y, size.width, size.height);
      } catch (error) {
        console.error('Error saving window state:', error);
      }
    };

    // Debounced save function to avoid excessive save calls during dragging/resizing
    const debouncedSave = (timeout: ReturnType<typeof setTimeout> | undefined, delay: number) => {
      if (timeout) {
        clearTimeout(timeout);
      }
      return setTimeout(saveWindowState, delay);
    };

    const unregisterMove = Events.On("common:WindowDidMove", async () => {
      // Debounce to avoid saving too frequently during window dragging
      moveTimeout = debouncedSave(moveTimeout, 500);
    });

    const unregisterResize = Events.On("common:WindowDidResize", async () => {
      // Debounce to avoid saving too frequently during window resizing
      resizeTimeout = debouncedSave(resizeTimeout, 500);
    });

    return () => {
      // Clear any pending timeouts and unregister event listeners
      if (moveTimeout) clearTimeout(moveTimeout);
      if (resizeTimeout) clearTimeout(resizeTimeout);
      unregisterMove();
      unregisterResize();
    };
  }, []);

  // Load configuration on component mount
  useEffect(() => {
    loadConfig();
    loadElevationState();
  }, []);

  const loadElevationState = async () => {
    try {
      setIsElevated(await IsElevated());
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to determine elevation state';
      toast({
        variant: "destructive",
        title: "Elevation Check Failed",
        description: errorMessage,
      });
      console.error('Could not determine elevation state:', err);
      // Degrade to offering the restart-as-admin action rather than hiding
      // it: RestartAsAdministrator is a documented no-op when already
      // elevated, so showing it to an elevated user is harmless, but
      // hiding it from an unelevated user with a failed probe removes
      // their only path to elevation.
      setIsElevated(false);
    }
  };

  const loadConfig = async () => {
    setLoading(true);
    try {
      const loadedConfig = await GetConfig();
      setConfig(loadedConfig || {});
      setIconRefreshToken((token) => token + 1);
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to load configuration';
      toast({
        variant: "destructive",
        title: "Configuration Error",
        description: errorMessage,
      });
      console.error('Error loading configuration:', err);
    } finally {
      setLoading(false);
    }
  };

  const handleLaunch = async (region: string, installationIndex: number) => {
    const launchKey = `${region}-${installationIndex}`;
    setLaunching(launchKey);
    
    try {
      console.log(`Launching installation ${installationIndex} from region ${region}`);
      const result = await LaunchInstallation(region, installationIndex);

      const installation = config[region]?.[installationIndex];

      // The user declined the UAC prompt. That is a deliberate choice, not a
      // failure, so it gets no toast at all.
      if (result.cancelled) {
        console.log('Launch cancelled at the UAC prompt');
        return;
      }

      console.log('Launch successful');

      // Informational, not destructive: the elevation was requested by the
      // installation, not by an error. Shown only on the first elevated launch
      // of this installation this session — Go owns that bookkeeping, so it
      // survives a webview reload.
      if (result.elevated && result.firstElevation) {
        toast({
          variant: "default",
          title: "Launched with elevation",
          description: `${installation?.name || 'Installation'} requires administrator rights — launched with elevation.`,
        });
        return;
      }

      if (result.elevated) {
        return;
      }

      // Show success notification
      toast({
        variant: "success",
        title: "Launch Successful",
        description: `${installation?.name || 'Installation'} has been launched successfully.`,
      });
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to launch installation';
      const installation = config[region]?.[installationIndex];
      toast({
        variant: "destructive",
        title: "Launch Failed",
        description: `Failed to launch ${installation?.name || 'installation'}: ${errorMessage}`,
      });
      console.error('Launch error:', err);
    } finally {
      setLaunching(null);
    }
  };

  const handleRestartAsAdministrator = async () => {
    setRestartingAsAdmin(true);
    try {
      // Resolving means either this process is exiting or the user declined —
      // both of which are silent. Only a rejection is worth reporting.
      await RestartAsAdministrator();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to restart as administrator';
      toast({
        variant: "destructive",
        title: "Restart Failed",
        description: errorMessage,
      });
      console.error('Restart as administrator error:', err);
    } finally {
      // Not reached on the success path when the process is exiting — that's
      // fine. On decline or error the app keeps running, so the flag must
      // clear here or the button would stay disabled forever.
      setRestartingAsAdmin(false);
    }
  };

  const handleAddInstallation = () => {
    setAddDialogOpen(true);
  };

  const handleEdit = (region: string, installationIndex: number) => {
    const installation = config[region]?.[installationIndex];
    if (installation) {
      setEditDialogData({
        region,
        installationIndex,
        installation
      });
      setEditDialogOpen(true);
    }
  };

  const handleDelete = (region: string, installationIndex: number) => {
    const installation = config[region]?.[installationIndex];
    if (installation) {
      setEditDialogData({
        region,
        installationIndex,
        installation
      });
      setDeleteDialogOpen(true);
    }
  };

  const handleDialogSuccess = (operation?: 'add' | 'edit' | 'delete') => {
    if (operation === 'add') {
      toast({
        variant: "success",
        title: "Installation Added",
        description: "The installation has been added successfully.",
      });
    } else if (operation === 'edit') {
      toast({
        variant: "success",
        title: "Installation Updated",
        description: "The installation has been updated successfully.",
      });
    } else if (operation === 'delete') {
      toast({
        variant: "success",
        title: "Installation Deleted",
        description: "The installation has been deleted successfully.",
      });
    }
    
    loadConfig(); // Reload configuration to reflect changes
  };

  const handleDialogError = (errorMessage: string) => {
    toast({
      variant: "destructive",
      title: "Operation Failed",
      description: errorMessage,
    });
  };

  const handleReorder = async (region: string, fromIndex: number, toIndex: number) => {
    try {
      console.log(`Reordering in region ${region}: moving from index ${fromIndex} to ${toIndex}`);
      await ReorderInstallationsInRegion(region, fromIndex, toIndex);
      console.log('Reorder successful');
      
      // Reload configuration to reflect the changes
      await loadConfig();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to reorder installations';
      toast({
        variant: "destructive",
        title: "Reorder Failed",
        description: errorMessage,
      });
      console.error('Reorder error:', err);
      
      // Reload config anyway to ensure UI is in sync
      await loadConfig();
    }
  };

  const handleRenameRegion = async (oldName: string, newName: string) => {
    try {
      console.log(`Renaming region from "${oldName}" to "${newName}"`);
      await RenameRegion(oldName, newName);
      console.log('Region rename successful');
      
      toast({
        variant: "success",
        title: "Region Renamed",
        description: `Region "${oldName}" has been renamed to "${newName}".`,
      });
      
      // Reload configuration to reflect the changes
      await loadConfig();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to rename region';
      toast({
        variant: "destructive",
        title: "Rename Failed",
        description: errorMessage,
      });
      console.error('Region rename error:', err);

      // Reload config anyway to ensure UI is in sync
      await loadConfig();

      // Re-throw so the dialog stays open and keeps the user's input
      throw err;
    }
  };

  // Get sorted regions (alphabetically)
  const sortedRegions = Object.keys(config).sort();
  const hasInstallations = sortedRegions.length > 0;

  return (
    <div className="min-h-screen bg-background p-6">
      <header className="flex items-center justify-between mb-8">
        <div className="flex items-center gap-4">
          <img src="/appicon.png" className="h-12 w-12" alt="MapleStory Launcher"/>
          <div>
            <h1 className="text-2xl font-bold text-foreground">MapleStory Launcher</h1>
            <p className="text-sm text-muted-foreground">Manage your MapleStory installations</p>
          </div>
        </div>
        
        <div className="flex items-center gap-2">
          {/* Every header control is size="icon" (h-9 w-9) so the row reads as
              one set of equal squares; the label each one used to carry now
              lives in title + aria-label. ThemeToggle is already size="icon"
              and sets the size the others match. */}
          {!isElevated && (
            <Button
              onClick={handleRestartAsAdministrator}
              variant="outline"
              size="icon"
              disabled={restartingAsAdmin}
              title="Restart atlas-tray with administrator rights"
              aria-label="Restart as administrator"
            >
              <ShieldAlert className="w-4 h-4" />
            </Button>
          )}
          <ThemeToggle />
          <Button
            onClick={loadConfig}
            variant="outline"
            size="icon"
            disabled={loading}
            title="Refresh installations"
            aria-label="Refresh installations"
          >
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
          </Button>
          <Button
            onClick={handleAddInstallation}
            size="icon"
            title="Add installation"
            aria-label="Add installation"
          >
            <Plus className="w-4 h-4" />
          </Button>
        </div>
      </header>


      {/* Loading state */}
      {loading && (
        <div className="text-center py-12">
          <RefreshCw className="w-8 h-8 animate-spin mx-auto text-muted-foreground mb-2" />
          <p className="text-muted-foreground">Loading configuration...</p>
        </div>
      )}

      {/* Main content */}
      {!loading && (
        <>
          {hasInstallations ? (
            <div className="space-y-4">
              {sortedRegions.map((region) => (
                <RegionSection
                  key={region}
                  region={region}
                  installations={config[region] || []}
                  onLaunch={handleLaunch}
                  onEdit={handleEdit}
                  onDelete={handleDelete}
                  onReorder={handleReorder}
                  onRenameRegion={handleRenameRegion}
                  existingRegions={sortedRegions}
                  launching={launching}
                  iconRefreshToken={iconRefreshToken}
                />
              ))}
            </div>
          ) : (
            <div className="text-center mt-12">
              <div className="text-muted-foreground mb-6">
                <p className="text-lg mb-2">No MapleStory installations configured.</p>
                <p>Get started by adding your first installation.</p>
              </div>
              <Button 
                onClick={handleAddInstallation}
                size="lg"
                className="flex items-center gap-2"
              >
                <Plus className="w-5 h-5" />
                Add Your First Installation
              </Button>
            </div>
          )}
        </>
      )}

      {/* Dialogs */}
      <AddEntryDialog
        open={addDialogOpen}
        onOpenChange={setAddDialogOpen}
        onSuccess={() => handleDialogSuccess('add')}
        onError={handleDialogError}
        existingRegions={sortedRegions}
        installations={config}
      />

      <EditEntryDialog
        open={editDialogOpen}
        onOpenChange={setEditDialogOpen}
        onSuccess={() => handleDialogSuccess('edit')}
        onError={handleDialogError}
        existingRegions={sortedRegions}
        region={editDialogData?.region || ''}
        installationIndex={editDialogData?.installationIndex || 0}
        installation={editDialogData?.installation || null}
        installations={config}
      />

      <DeleteEntryDialog
        open={deleteDialogOpen}
        onOpenChange={setDeleteDialogOpen}
        onSuccess={() => handleDialogSuccess('delete')}
        onError={handleDialogError}
        region={editDialogData?.region || ''}
        installationIndex={editDialogData?.installationIndex || 0}
        installation={editDialogData?.installation || null}
      />
      
      <Toaster />
    </div>
  )
}

export default App
