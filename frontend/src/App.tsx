import { useState, useEffect } from 'react'
import { Button } from "@/components/ui/button";
import { Events } from "@wailsio/runtime";
import { HandleWindowClose } from '../bindings/changeme/app';

function App() {
  const [installations] = useState([
    { id: 1, region: 'NA', name: 'v90', path: 'C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe' },
    { id: 2, region: 'NA', name: 'v97', path: 'C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe' },
    { id: 3, region: 'KMS', name: 'v1.2.347', path: 'C:\\Games\\MapleStory\\KMS\\1.2.347\\MapleStory.exe' },
  ]);

  useEffect(() => {
    // Handle window closing event to implement minimize-to-tray behavior
    const unregister = Events.On("common:WindowClosing", async () => {
      try {
        const shouldClose = await HandleWindowClose();
        console.log(`Window close handling result: ${shouldClose}`);
        // The backend will handle the actual minimize-to-tray logic
        // If shouldClose is false, the window will be hidden instead of closed
      } catch (error) {
        console.error('Error handling window close:', error);
      }
    });

    return unregister;
  }, []);

  const handleLaunch = (installation: typeof installations[0]) => {
    // TODO: This will call the backend service to launch the game
    console.log(`Launching ${installation.name} from ${installation.region}`);
  };

  const handleAddInstallation = () => {
    // TODO: This will open a dialog to add a new installation
    console.log('Add new installation');
  };

  return (
    <div className="min-h-screen bg-background p-6">
      <header className="flex items-center justify-between mb-8">
        <div className="flex items-center gap-4">
          <img src="/wails.png" className="h-12 w-12" alt="MapleStory Launcher"/>
          <div>
            <h1 className="text-2xl font-bold text-foreground">MapleStory Launcher</h1>
            <p className="text-sm text-muted-foreground">Manage your MapleStory installations</p>
          </div>
        </div>
        <Button onClick={handleAddInstallation} variant="outline">
          Add Installation
        </Button>
      </header>

      <div className="space-y-6">
        {/* Group installations by region */}
        {Object.entries(
          installations.reduce((groups, installation) => {
            const region = installation.region;
            if (!groups[region]) groups[region] = [];
            groups[region].push(installation);
            return groups;
          }, {} as Record<string, typeof installations>)
        ).map(([region, regionInstallations]) => (
          <div key={region} className="bg-card rounded-lg border p-4">
            <h2 className="text-lg font-semibold mb-4 text-foreground">{region}</h2>
            <div className="space-y-2">
              {regionInstallations.map((installation) => (
                <div key={installation.id} className="flex items-center justify-between p-3 bg-background rounded border hover:bg-accent transition-colors">
                  <div className="flex items-center gap-3">
                    <div className="w-8 h-8 bg-primary/10 rounded flex items-center justify-center">
                      <span className="text-xs font-mono text-primary">MS</span>
                    </div>
                    <div>
                      <div className="font-medium text-foreground">{installation.name}</div>
                      <div className="text-xs text-muted-foreground font-mono truncate max-w-md">
                        {installation.path}
                      </div>
                    </div>
                  </div>
                  <Button onClick={() => handleLaunch(installation)} size="sm">
                    Launch
                  </Button>
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>

      {installations.length === 0 && (
        <div className="text-center mt-12">
          <div className="text-muted-foreground mb-4">
            <p>No MapleStory installations found.</p>
            <p>Click "Add Installation" to get started.</p>
          </div>
        </div>
      )}
    </div>
  )
}

export default App
