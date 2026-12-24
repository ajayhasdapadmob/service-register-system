
import { initializeApp } from "https://www.gstatic.com/firebasejs/11.10.0/firebase-app.js";
import { getAuth } from "https://www.gstatic.com/firebasejs/11.10.0/firebase-auth.js";
import { getFirestore } from "https://www.gstatic.com/firebasejs/11.10.0/firebase-firestore.js";

const firebaseConfig = {
  apiKey: "AIzaSyBoj1ZFzriWOVqjKQL9nDvqPSZt4zrhx0E",
  authDomain: "service-register-system.firebaseapp.com",
  projectId: "service-register-system",
  storageBucket: "service-register-system.firebasestorage.app",
  messagingSenderId: "1086332928060",
  appId: "1:1086332928060:web:49d3191b3bc2dc4d898339",
  measurementId: "G-2Z631TBE0D"
};

const app = initializeApp(firebaseConfig);

const auth = getAuth(app);
const db = getFirestore(app);

export { app, auth, db };
