import AppShell from '@/app/AppShell';
import { AuthProvider } from '@/features/auth/AuthContext';

function App() {
  return (
    <AuthProvider>
      <AppShell />
    </AuthProvider>
  );
}

export default App;
