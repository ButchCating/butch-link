plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.butchcating.butchlink"
    compileSdk = 34

    defaultConfig {
        applicationId = "com.butchcating.butchlink"
        minSdk = 26
        targetSdk = 34
        versionCode = (project.findProperty("APP_VERSION_CODE") as String?)?.toIntOrNull() ?: 130
        versionName = (project.findProperty("APP_VERSION_NAME") as String?) ?: "1.3.0"
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            // Sign with debug key if no release keystore is provided so APK is directly installable
            signingConfig = signingConfigs.getByName("debug")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar", "*.jar"))))
    implementation("androidx.core:core-ktx:1.13.1")
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.webkit:webkit:1.12.1")
}
