import { useState, useEffect } from 'react'
import {GreetService} from "../bindings/changeme";
import {Events, WML} from "@wailsio/runtime";
import { Button } from "@/components/ui/button";

function App() {
  const [name, setName] = useState<string>('');
  const [result, setResult] = useState<string>('Please enter your name below 👇');
  const [time, setTime] = useState<string>('Listening for Time event...');

  const doGreet = () => {
    let localName = name;
    if (!localName) {
      localName = 'anonymous';
    }
    GreetService.Greet(localName).then((resultValue: string) => {
      setResult(resultValue);
    }).catch((err: any) => {
      console.log(err);
    });
  }

  useEffect(() => {
    Events.On('time', (timeValue: any) => {
      setTime(timeValue.data);
    });
    // Reload WML so it picks up the wml tags
    WML.Reload();
  }, []);

  return (
    <div className="min-h-screen bg-background flex flex-col items-center justify-center p-8">
      <div className="flex items-center gap-8 mb-8">
        <a data-wml-openURL="https://wails.io" className="transition-transform hover:scale-105">
          <img src="/wails.png" className="h-24 w-24" alt="Wails logo"/>
        </a>
        <a data-wml-openURL="https://reactjs.org" className="transition-transform hover:scale-105">
          <img src="/react.svg" className="h-24 w-24 animate-spin" alt="React logo" style={{animationDuration: '10s'}}/>
        </a>
      </div>
      
      <h1 className="text-4xl font-bold mb-6 text-foreground">Wails + React + Tailwind</h1>
      
      <div className="text-lg mb-6 text-muted-foreground max-w-md text-center">{result}</div>
      
      <div className="bg-card p-6 rounded-lg shadow-sm border w-full max-w-md">
        <div className="flex flex-col gap-4">
          <input 
            className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background file:border-0 file:bg-transparent file:text-sm file:font-medium placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50" 
            value={name} 
            onChange={(e) => setName(e.target.value)} 
            type="text" 
            placeholder="Enter your name..."
            autoComplete="off"
          />
          <Button onClick={doGreet} className="w-full">
            Greet
          </Button>
        </div>
      </div>
      
      <div className="mt-8 flex flex-col items-center gap-2 text-sm text-muted-foreground">
        <p>Click on the Wails logo to learn more</p>
        <p className="font-mono">{time}</p>
      </div>
    </div>
  )
}

export default App
